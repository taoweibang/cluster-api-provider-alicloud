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
	"fmt"
	"time"

	"github.com/pkg/errors"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"k8s.io/klog/v2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"

	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util"
	capiannotations "sigs.k8s.io/cluster-api/util/annotations"
	"sigs.k8s.io/cluster-api/util/patch"
	"sigs.k8s.io/cluster-api/util/predicates"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/scope"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services/ecs"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services/securitygroup"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services/slb"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services/vpc"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/logger"
)

const (
	deleteRequeueAfter = 20 * time.Second
)

// AliCloudClusterReconciler reconciles an AliCloudCluster object.
type AliCloudClusterReconciler struct {
	client.Client
	Recorder             record.EventRecorder
	ecsServiceFactory    func(context.Context, scope.ECSScope) (services.ECSInterface, error)
	vpcServiceFactory    func(context.Context, *scope.ClusterScope) (services.VPCInterface, error)
	slbServiceFactory    func(context.Context, scope.SLBScope) (services.SLBInterface, error)
	securityGroupFactory func(context.Context, *scope.ClusterScope) (services.SecurityGroupInterface, error)
	WatchFilterValue     string
}

// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudclusters,verbs=get;list;watch;update;patch;delete
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudclusters/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=cluster.x-k8s.io,resources=clusters;clusters/status,verbs=get;list;watch;patch;update
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudclusterroleidentities;alicloudclusterstaticidentities,verbs=get;list;watch
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudclustercontrolleridentities,verbs=get;list;watch;create

func (r *AliCloudClusterReconciler) Reconcile(ctx context.Context, req ctrl.Request) (_ ctrl.Result, reterr error) {
	log := logger.FromContext(ctx)

	alicloudCluster := &infrav1.AliCloudCluster{}
	err := r.Get(ctx, req.NamespacedName, alicloudCluster)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return reconcile.Result{}, nil
		}
		return reconcile.Result{}, err
	}

	alicloudCluster.Default()

	cluster, err := util.GetOwnerCluster(ctx, r.Client, alicloudCluster.ObjectMeta)
	if err != nil {
		return reconcile.Result{}, err
	}

	if cluster == nil {
		log.Info("Cluster Controller has not yet set OwnerRef")
		return reconcile.Result{}, nil
	}

	log = log.WithValues("cluster", klog.KObj(cluster))

	if capiannotations.IsPaused(cluster, alicloudCluster) {
		log.Info("AliCloudCluster or owning Cluster is paused, not reconciling")
		return ctrl.Result{}, nil
	}

	clusterScope, err := scope.NewClusterScope(scope.ClusterScopeParams{
		Client:          r.Client,
		Logger:          log,
		Cluster:         cluster,
		AliCloudCluster: alicloudCluster,
		ControllerName:  "alicloudcluster",
	})
	if err != nil {
		return reconcile.Result{}, errors.Errorf("failed to create scope: %+v", err)
	}

	defer func() {
		if err := clusterScope.Close(); err != nil && reterr == nil {
			reterr = err
		}
	}()

	if !alicloudCluster.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, clusterScope)
	}

	return r.reconcileNormal(ctx, clusterScope)
}

func (r *AliCloudClusterReconciler) reconcileDelete(ctx context.Context, clusterScope *scope.ClusterScope) (ctrl.Result, error) {
	if !controllerutil.ContainsFinalizer(clusterScope.AliCloudCluster, infrav1.ClusterFinalizer) {
		clusterScope.Info("No finalizer on AliCloudCluster, skipping deletion reconciliation")
		return reconcile.Result{}, nil
	}

	// Clear Ready so CLI columns reflect teardown (status was left True from the last successful reconcile).
	clusterScope.AliCloudCluster.Status.Ready = false

	clusterScope.Info("Reconciling AliCloudCluster delete")

	numDependencies, err := r.dependencyCount(ctx, clusterScope)
	if err != nil {
		clusterScope.Error(err, "error getting AliCloudCluster dependencies")
		return reconcile.Result{}, err
	}

	if numDependencies > 0 {
		clusterScope.Info("AliCloudCluster still has dependencies - requeue needed", "dependencyCount", numDependencies)
		return reconcile.Result{RequeueAfter: deleteRequeueAfter}, nil
	}

	clusterScope.Info("AliCloudCluster has no dependent resources, proceeding with deletion")

	slbSvc, err := r.getSLBService(ctx, clusterScope)
	if err != nil {
		return reconcile.Result{}, err
	}
	ecsSvc, err := r.getECSService(ctx, clusterScope)
	if err != nil {
		return reconcile.Result{}, err
	}
	sgService, err := r.getSecurityGroupService(ctx, clusterScope)
	if err != nil {
		return reconcile.Result{}, err
	}
	vpcSvc, err := r.getVPCService(ctx, clusterScope)
	if err != nil {
		return reconcile.Result{}, err
	}

	allErrs := []error{}

	if err := slbSvc.DeleteLoadbalancers(ctx); err != nil {
		allErrs = append(allErrs, errors.Wrap(err, "error deleting load balancers"))
	}

	if err := ecsSvc.DeleteBastion(); err != nil {
		allErrs = append(allErrs, errors.Wrap(err, "error deleting bastion"))
	}

	if err := sgService.DeleteSecurityGroups(); err != nil {
		allErrs = append(allErrs, errors.Wrap(err, "error deleting security groups"))
	}

	if err := vpcSvc.DeleteNetwork(); err != nil {
		allErrs = append(allErrs, errors.Wrap(err, "error deleting network"))
	}

	if len(allErrs) > 0 {
		return reconcile.Result{}, errors.Errorf("failed to delete cluster resources: %v", allErrs)
	}

	controllerutil.RemoveFinalizer(clusterScope.AliCloudCluster, infrav1.ClusterFinalizer)
	return reconcile.Result{}, nil
}

func (r *AliCloudClusterReconciler) reconcileNormal(ctx context.Context, clusterScope *scope.ClusterScope) (reconcile.Result, error) {
	clusterScope.Info("Reconciling AliCloudCluster")

	alicloudCluster := clusterScope.AliCloudCluster

	if controllerutil.AddFinalizer(alicloudCluster, infrav1.ClusterFinalizer) {
		if err := clusterScope.PatchObject(); err != nil {
			return reconcile.Result{}, err
		}
	}

	vpcSvc, err := r.getVPCService(ctx, clusterScope)
	if err != nil {
		return reconcile.Result{}, err
	}
	sgService, err := r.getSecurityGroupService(ctx, clusterScope)
	if err != nil {
		return reconcile.Result{}, err
	}
	ecsSvc, err := r.getECSService(ctx, clusterScope)
	if err != nil {
		return reconcile.Result{}, err
	}
	slbSvc, err := r.getSLBService(ctx, clusterScope)
	if err != nil {
		return reconcile.Result{}, err
	}

	if err := vpcSvc.ReconcileNetwork(); err != nil {
		clusterScope.Error(err, "failed to reconcile network")
		return reconcile.Result{}, err
	}

	if err := sgService.ReconcileSecurityGroups(); err != nil {
		clusterScope.Error(err, "failed to reconcile security groups")
		return reconcile.Result{}, err
	}

	if err := ecsSvc.ReconcileBastion(); err != nil {
		clusterScope.Error(err, "failed to reconcile bastion host")
		return reconcile.Result{}, err
	}

	if err := slbSvc.ReconcileLoadbalancers(ctx); err != nil {
		clusterScope.Error(err, "failed to reconcile load balancer")
		return reconcile.Result{}, err
	}

	retryAfterDuration := 15 * time.Second
	if alicloudCluster.Status.Network.APIServerSLB.DNSName == "" {
		clusterScope.Info("Waiting on API server SLB DNS name")
		return reconcile.Result{RequeueAfter: retryAfterDuration}, nil
	}

	desiredHost := alicloudCluster.Status.Network.APIServerSLB.DNSName
	desiredPort := clusterScope.APIServerPort()
	alicloudCluster.Spec.ControlPlaneEndpoint = clusterv1beta1.APIEndpoint{
		Host: desiredHost,
		Port: desiredPort,
	}

	// CAPI only copies infra controlPlaneEndpoint into Cluster when Cluster's endpoint is invalid.
	// KubeadmControlPlane may have already set the first control plane node's public IP, so the
	// management cluster keeps talking to the node instead of the API server SLB — patch Cluster to match.
	capiCluster := clusterScope.Cluster
	if capiCluster.Spec.ControlPlaneEndpoint.Host != desiredHost || capiCluster.Spec.ControlPlaneEndpoint.Port != desiredPort {
		clusterScope.Info("Patching Cluster controlPlaneEndpoint to match API server SLB",
			"fromHost", capiCluster.Spec.ControlPlaneEndpoint.Host, "fromPort", capiCluster.Spec.ControlPlaneEndpoint.Port,
			"toHost", desiredHost, "toPort", desiredPort)
		ch, err := patch.NewHelper(capiCluster, r.Client)
		if err != nil {
			return reconcile.Result{}, errors.Wrap(err, "init Cluster patch helper")
		}
		capiCluster.Spec.ControlPlaneEndpoint = clusterv1.APIEndpoint{
			Host: desiredHost,
			Port: desiredPort,
		}
		if err := ch.Patch(ctx, capiCluster); err != nil {
			return reconcile.Result{}, errors.Wrap(err, "patch Cluster controlPlaneEndpoint to SLB endpoint")
		}
	}

	for _, vs := range clusterScope.VSwitches().FilterPrivate() {
		clusterScope.SetFailureDomain(vs.ZoneID, clusterv1.FailureDomain{
			ControlPlane: boolPtr(true),
		})
	}

	alicloudCluster.Status.Ready = true
	alicloudCluster.Status.Initialization.Provisioned = true
	return reconcile.Result{}, nil
}

func (r *AliCloudClusterReconciler) getECSService(ctx context.Context, scope *scope.ClusterScope) (services.ECSInterface, error) {
	if r.ecsServiceFactory != nil {
		return r.ecsServiceFactory(ctx, scope)
	}
	return ecs.NewService(ctx, scope)
}

func (r *AliCloudClusterReconciler) getSLBService(ctx context.Context, scope *scope.ClusterScope) (services.SLBInterface, error) {
	if r.slbServiceFactory != nil {
		return r.slbServiceFactory(ctx, scope)
	}
	return slb.NewService(ctx, scope)
}

func (r *AliCloudClusterReconciler) getVPCService(ctx context.Context, scope *scope.ClusterScope) (services.VPCInterface, error) {
	if r.vpcServiceFactory != nil {
		return r.vpcServiceFactory(ctx, scope)
	}
	return vpc.NewService(ctx, scope)
}

func (r *AliCloudClusterReconciler) getSecurityGroupService(ctx context.Context, scope *scope.ClusterScope) (services.SecurityGroupInterface, error) {
	if r.securityGroupFactory != nil {
		return r.securityGroupFactory(ctx, scope)
	}
	return securitygroup.NewService(ctx, scope)
}

func (r *AliCloudClusterReconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager, options controller.Options) error {
	log := logger.FromContext(ctx)
	c, err := ctrl.NewControllerManagedBy(mgr).
		WithOptions(options).
		For(&infrav1.AliCloudCluster{}).
		WithEventFilter(predicates.ResourceHasFilterLabel(mgr.GetScheme(), log.GetLogger(), r.WatchFilterValue)).
		WithEventFilter(predicates.ResourceIsNotExternallyManaged(mgr.GetScheme(), log.GetLogger())).
		Build(r)
	if err != nil {
		return errors.Wrap(err, "error creating controller")
	}

	return c.Watch(
		source.Kind[client.Object](mgr.GetCache(), &clusterv1.Cluster{},
			handler.EnqueueRequestsFromMapFunc(r.requeueAliCloudClusterForUnpausedCluster(ctx, log)),
			predicates.ClusterUnpaused(mgr.GetScheme(), log.GetLogger()),
		))
}

func (r *AliCloudClusterReconciler) requeueAliCloudClusterForUnpausedCluster(_ context.Context, _ logger.Wrapper) handler.MapFunc {
	return func(ctx context.Context, o client.Object) []ctrl.Request {
		c, ok := o.(*clusterv1.Cluster)
		if !ok {
			klog.Errorf("Expected a Cluster but got a %T", o)
			return nil
		}

		if !c.ObjectMeta.DeletionTimestamp.IsZero() {
			return nil
		}

		if !c.Spec.InfrastructureRef.IsDefined() {
			return nil
		}

		if c.Spec.InfrastructureRef.Kind != "AliCloudCluster" {
			return nil
		}

		alicloudCluster := &infrav1.AliCloudCluster{}
		key := types.NamespacedName{Namespace: c.Namespace, Name: c.Spec.InfrastructureRef.Name}

		if err := r.Get(ctx, key, alicloudCluster); err != nil {
			return nil
		}

		if capiannotations.IsExternallyManaged(alicloudCluster) {
			return nil
		}

		return []ctrl.Request{
			{NamespacedName: client.ObjectKey{Namespace: c.Namespace, Name: c.Spec.InfrastructureRef.Name}},
		}
	}
}

func (r *AliCloudClusterReconciler) dependencyCount(ctx context.Context, clusterScope *scope.ClusterScope) (int, error) {
	clusterName := clusterScope.Name()
	namespace := clusterScope.Namespace()

	listOptions := []client.ListOption{
		client.InNamespace(namespace),
		client.MatchingLabels(map[string]string{clusterv1beta1.ClusterNameLabel: clusterName}),
	}

	machines := &infrav1.AliCloudMachineList{}
	if err := r.Client.List(ctx, machines, listOptions...); err != nil {
		return 0, fmt.Errorf("failed to list machines for cluster %s/%s: %w", namespace, clusterName, err)
	}

	return len(machines.Items), nil
}

func boolPtr(b bool) *bool {
	return &b
}
