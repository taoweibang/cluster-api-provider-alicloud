/*
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controllers

import (
	"context"
	"time"

	"github.com/pkg/errors"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/tools/record"
	"k8s.io/klog/v2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"

	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util"
	capiannotations "sigs.k8s.io/cluster-api/util/annotations"
	"sigs.k8s.io/cluster-api/util/predicates"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	ackv1beta2 "sigs.k8s.io/cluster-api-provider-alicloud/v2/controlplane/ack/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/scope"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services"
	acksvc "sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services/ack"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services/securitygroup"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services/vpc"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/logger"
)

const (
	// ackControlPlaneFinalizer allows the controller to clean up resources on delete.
	ackControlPlaneFinalizer = ackv1beta2.ManagedControlPlaneFinalizer

	// ackReadyRequeueAfter is the requeue duration when the ACK cluster is not yet ready.
	ackReadyRequeueAfter = 30 * time.Second
)

// ACK node security group roles.
var defaultACKSecurityGroupRoles = []infrav1.SecurityGroupRole{
	infrav1.SecurityGroupNode,
	infrav1.SecurityGroupControlPlane,
}

// AliCloudManagedControlPlaneReconciler reconciles AliCloudManagedControlPlane objects.
type AliCloudManagedControlPlaneReconciler struct {
	client.Client
	Recorder          record.EventRecorder
	WatchFilterValue  string
	vpcServiceFactory func(context.Context, *scope.ManagedControlPlaneScope) (services.VPCInterface, error)
	sgServiceFactory  func(context.Context, *scope.ManagedControlPlaneScope) (services.SecurityGroupInterface, error)
	ackServiceFactory func(context.Context, *scope.ManagedControlPlaneScope) (services.ACKInterface, error)
}

// +kubebuilder:rbac:groups=controlplane.cluster.x-k8s.io,resources=alicloudmanagedcontrolplanes,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=controlplane.cluster.x-k8s.io,resources=alicloudmanagedcontrolplanes/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=cluster.x-k8s.io,resources=clusters;clusters/status,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch;create;update;patch
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudclusterstaticidentities;alicloudclusterroleidentities,verbs=get;list;watch
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudclustercontrolleridentities,verbs=get;list;watch;create

func (r *AliCloudManagedControlPlaneReconciler) Reconcile(ctx context.Context, req ctrl.Request) (_ ctrl.Result, reterr error) {
	log := logger.FromContext(ctx)

	mcp := &ackv1beta2.AliCloudManagedControlPlane{}
	if err := r.Get(ctx, req.NamespacedName, mcp); err != nil {
		if apierrors.IsNotFound(err) {
			return reconcile.Result{}, nil
		}
		return reconcile.Result{}, err
	}

	// Apply defaults (webhook may not have run for manually created objects).
	mcp.Default()

	cluster, err := util.GetOwnerCluster(ctx, r.Client, mcp.ObjectMeta)
	if err != nil {
		return reconcile.Result{}, err
	}
	if cluster == nil {
		log.Info("Cluster Controller has not yet set OwnerRef")
		return reconcile.Result{}, nil
	}

	log = log.WithValues("cluster", klog.KObj(cluster))

	if capiannotations.IsPaused(cluster, mcp) {
		log.Info("AliCloudManagedControlPlane or owning Cluster is paused, not reconciling")
		return ctrl.Result{}, nil
	}

	mcpScope, err := scope.NewManagedControlPlaneScope(scope.ManagedControlPlaneScopeParams{
		Client:                      r.Client,
		Logger:                      log,
		Cluster:                     cluster,
		AliCloudManagedControlPlane: mcp,
		ControllerName:              "alicloudmanagedcontrolplane",
	})
	if err != nil {
		return reconcile.Result{}, errors.Wrap(err, "failed to create managed control plane scope")
	}

	defer func() {
		if err := mcpScope.Close(); err != nil && reterr == nil {
			reterr = err
		}
	}()

	if !mcp.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, mcpScope)
	}

	return r.reconcileNormal(ctx, mcpScope)
}

func (r *AliCloudManagedControlPlaneReconciler) reconcileNormal(ctx context.Context, mcpScope *scope.ManagedControlPlaneScope) (ctrl.Result, error) {
	mcpScope.Info("Reconciling AliCloudManagedControlPlane")

	mcp := mcpScope.AliCloudManagedControlPlane

	if controllerutil.AddFinalizer(mcp, ackControlPlaneFinalizer) {
		if err := mcpScope.PatchObject(); err != nil {
			return reconcile.Result{}, err
		}
	}

	// Reconcile network (VPC, VSwitches, NAT).
	vpcSvc, err := r.getVPCService(ctx, mcpScope)
	if err != nil {
		return reconcile.Result{}, err
	}
	if err := vpcSvc.ReconcileNetwork(); err != nil {
		mcpScope.Error(err, "failed to reconcile network for ACK cluster")
		return reconcile.Result{}, err
	}

	// Reconcile security groups for ACK nodes.
	sgSvc, err := r.getSGService(ctx, mcpScope)
	if err != nil {
		return reconcile.Result{}, err
	}
	if err := sgSvc.ReconcileSecurityGroups(); err != nil {
		mcpScope.Error(err, "failed to reconcile security groups for ACK cluster")
		return reconcile.Result{}, err
	}

	// Reconcile the ACK cluster.
	ackSvc, err := r.getACKService(ctx, mcpScope)
	if err != nil {
		return reconcile.Result{}, err
	}
	if err := ackSvc.ReconcileACKCluster(ctx); err != nil {
		mcpScope.Error(err, "failed to reconcile ACK cluster")
		return reconcile.Result{}, err
	}

	// If the cluster is not ready yet, requeue.
	if !mcp.Status.Ready {
		mcpScope.Info("ACK cluster not ready, requeueing")
		return reconcile.Result{RequeueAfter: ackReadyRequeueAfter}, nil
	}

	// Fetch and store kubeconfig once cluster is running.
	ackSvcImpl, ok := ackSvc.(*acksvc.Service)
	if ok {
		if err := ackSvcImpl.ReconcileKubeconfig(ctx, r.Client); err != nil {
			mcpScope.Error(err, "failed to reconcile ACK kubeconfig")
			return reconcile.Result{}, err
		}
	}

	// Set failure domains from VSwitches that have a known ZoneID.
	for _, vs := range mcpScope.VSwitches().FilterPrivate() {
		if vs.ZoneID == "" {
			continue
		}
		mcpScope.SetFailureDomain(vs.ZoneID, clusterv1.FailureDomain{
			ControlPlane: boolPtr(true),
		})
	}

	return reconcile.Result{}, nil
}

//nolint:unparam // ctrl.Result is always empty; signature matches reconcile entrypoint style.
func (r *AliCloudManagedControlPlaneReconciler) reconcileDelete(ctx context.Context, mcpScope *scope.ManagedControlPlaneScope) (ctrl.Result, error) {
	mcpScope.Info("Reconciling AliCloudManagedControlPlane delete")

	mcp := mcpScope.AliCloudManagedControlPlane

	if !controllerutil.ContainsFinalizer(mcp, ackControlPlaneFinalizer) {
		mcpScope.Info("No finalizer on AliCloudManagedControlPlane, skipping deletion reconciliation")
		return reconcile.Result{}, nil
	}

	// Delete the ACK cluster.
	ackSvc, err := r.getACKService(ctx, mcpScope)
	if err != nil {
		return reconcile.Result{}, err
	}
	if err := ackSvc.DeleteACKCluster(ctx); err != nil {
		mcpScope.Error(err, "failed to delete ACK cluster")
		return reconcile.Result{}, err
	}

	// Delete security groups.
	sgSvc, err := r.getSGService(ctx, mcpScope)
	if err != nil {
		return reconcile.Result{}, err
	}
	if err := sgSvc.DeleteSecurityGroups(); err != nil {
		mcpScope.Error(err, "failed to delete security groups")
		return reconcile.Result{}, err
	}

	// Delete network (only if CAPALI created it).
	vpcSvc, err := r.getVPCService(ctx, mcpScope)
	if err != nil {
		return reconcile.Result{}, err
	}
	if err := vpcSvc.DeleteNetwork(); err != nil {
		mcpScope.Error(err, "failed to delete network")
		return reconcile.Result{}, err
	}

	controllerutil.RemoveFinalizer(mcp, ackControlPlaneFinalizer)
	return reconcile.Result{}, nil
}

func (r *AliCloudManagedControlPlaneReconciler) getVPCService(ctx context.Context, s *scope.ManagedControlPlaneScope) (services.VPCInterface, error) {
	if r.vpcServiceFactory != nil {
		return r.vpcServiceFactory(ctx, s)
	}
	return vpc.NewManagedService(ctx, s)
}

func (r *AliCloudManagedControlPlaneReconciler) getSGService(ctx context.Context, s *scope.ManagedControlPlaneScope) (services.SecurityGroupInterface, error) {
	if r.sgServiceFactory != nil {
		return r.sgServiceFactory(ctx, s)
	}
	return securitygroup.NewManagedService(ctx, s, defaultACKSecurityGroupRoles)
}

func (r *AliCloudManagedControlPlaneReconciler) getACKService(ctx context.Context, s *scope.ManagedControlPlaneScope) (services.ACKInterface, error) {
	if r.ackServiceFactory != nil {
		return r.ackServiceFactory(ctx, s)
	}
	return acksvc.NewService(ctx, s)
}

// SetupWithManager sets up the AliCloudManagedControlPlaneReconciler with the manager.
func (r *AliCloudManagedControlPlaneReconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager, options controller.Options) error {
	log := logger.FromContext(ctx)

	c, err := ctrl.NewControllerManagedBy(mgr).
		WithOptions(options).
		For(&ackv1beta2.AliCloudManagedControlPlane{}).
		WithEventFilter(predicates.ResourceHasFilterLabel(mgr.GetScheme(), log.GetLogger(), r.WatchFilterValue)).
		Build(r)
	if err != nil {
		return errors.Wrap(err, "error creating AliCloudManagedControlPlane controller")
	}

	return c.Watch(
		source.Kind[client.Object](mgr.GetCache(), &clusterv1.Cluster{},
			handler.EnqueueRequestsFromMapFunc(r.requeueACPForUnpausedCluster(ctx, log)),
			predicates.ClusterUnpaused(mgr.GetScheme(), log.GetLogger()),
		))
}

func (r *AliCloudManagedControlPlaneReconciler) requeueACPForUnpausedCluster(_ context.Context, log logger.Wrapper) handler.MapFunc {
	return func(ctx context.Context, o client.Object) []ctrl.Request {
		c, ok := o.(*clusterv1.Cluster)
		if !ok {
			klog.Errorf("Expected a Cluster but got a %T", o)
			return nil
		}

		if !c.ObjectMeta.DeletionTimestamp.IsZero() {
			return nil
		}

		if !c.Spec.ControlPlaneRef.IsDefined() {
			return nil
		}

		if c.Spec.ControlPlaneRef.Kind != ackv1beta2.AliCloudManagedControlPlaneKind {
			return nil
		}

		return []ctrl.Request{
			{NamespacedName: client.ObjectKey{Namespace: c.Namespace, Name: c.Spec.ControlPlaneRef.Name}},
		}
	}
}

func boolPtr(b bool) *bool {
	return &b
}
