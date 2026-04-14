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

	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	exputil "sigs.k8s.io/cluster-api/exp/util"
	"sigs.k8s.io/cluster-api/util"
	capiannotations "sigs.k8s.io/cluster-api/util/annotations"
	"sigs.k8s.io/cluster-api/util/patch"
	"sigs.k8s.io/cluster-api/util/predicates"

	ackv1beta2 "sigs.k8s.io/cluster-api-provider-alicloud/v2/controlplane/ack/api/v1beta2"
	expinfrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/exp/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/scope"
	acksvc "sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services/ack"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/logger"
)

const (
	// machinePoolFinalizer is the finalizer for AliCloudManagedMachinePool.
	machinePoolFinalizer = "alicloudmanagedmachinepool.infrastructure.cluster.x-k8s.io"

	// nodePoolReadyRequeueAfter is the requeue interval when a node pool is not yet ready.
	nodePoolReadyRequeueAfter = 20 * time.Second
)

// AliCloudManagedMachinePoolReconciler reconciles AliCloudManagedMachinePool objects.
type AliCloudManagedMachinePoolReconciler struct {
	client.Client
	Recorder         record.EventRecorder
	WatchFilterValue string
}

// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudmanagedmachinepools,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudmanagedmachinepools/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=cluster.x-k8s.io,resources=machinepools;machinepools/status,verbs=get;list;watch
// +kubebuilder:rbac:groups=cluster.x-k8s.io,resources=clusters;clusters/status,verbs=get;list;watch
// +kubebuilder:rbac:groups=controlplane.cluster.x-k8s.io,resources=alicloudmanagedcontrolplanes,verbs=get;list;watch

func (r *AliCloudManagedMachinePoolReconciler) Reconcile(ctx context.Context, req ctrl.Request) (_ ctrl.Result, reterr error) {
	log := logger.FromContext(ctx)

	pool := &expinfrav1.AliCloudManagedMachinePool{}
	if err := r.Get(ctx, req.NamespacedName, pool); err != nil {
		if apierrors.IsNotFound(err) {
			return reconcile.Result{}, nil
		}
		return reconcile.Result{}, err
	}

	// Find the owner MachinePool first (it carries the cluster label).
	machinePool, err := exputil.GetOwnerMachinePool(ctx, r.Client, pool.ObjectMeta)
	if err != nil {
		return reconcile.Result{}, errors.Wrap(err, "getting owner MachinePool for AliCloudManagedMachinePool")
	}
	if machinePool == nil {
		log.Info("MachinePool Controller has not yet set OwnerRef")
		return reconcile.Result{}, nil
	}

	// Find the owner Cluster via the MachinePool's metadata labels.
	cluster, err := util.GetClusterFromMetadata(ctx, r.Client, machinePool.ObjectMeta)
	if err != nil {
		log.Info("Failed to retrieve Cluster from MachinePool")
		return reconcile.Result{}, nil
	}
	if cluster == nil {
		log.Info("Cluster not found for AliCloudManagedMachinePool")
		return reconcile.Result{}, nil
	}

	log = log.WithValues("cluster", klog.KObj(cluster))

	if capiannotations.IsPaused(cluster, pool) {
		log.Info("AliCloudManagedMachinePool or owning Cluster is paused, not reconciling")
		return ctrl.Result{}, nil
	}

	// Find the AliCloudManagedControlPlane.
	controlPlane := &ackv1beta2.AliCloudManagedControlPlane{}
	controlPlaneKey := types.NamespacedName{
		Namespace: cluster.Namespace,
		Name:      cluster.Spec.ControlPlaneRef.Name,
	}
	if err := r.Get(ctx, controlPlaneKey, controlPlane); err != nil {
		if apierrors.IsNotFound(err) {
			log.Info("AliCloudManagedControlPlane not found, will retry")
			return reconcile.Result{RequeueAfter: nodePoolReadyRequeueAfter}, nil
		}
		return reconcile.Result{}, errors.Wrap(err, "getting AliCloudManagedControlPlane")
	}

	if !controlPlane.Status.Ready {
		log.Info("AliCloudManagedControlPlane not ready, requeueing node pool reconciliation")
		return reconcile.Result{RequeueAfter: nodePoolReadyRequeueAfter}, nil
	}

	// Build the ManagedControlPlaneScope.
	mcpScope, err := scope.NewManagedControlPlaneScope(scope.ManagedControlPlaneScopeParams{
		Client:                      r.Client,
		Logger:                      log,
		Cluster:                     cluster,
		AliCloudManagedControlPlane: controlPlane,
		ControllerName:              "alicloudmanagedmachinepool",
	})
	if err != nil {
		return reconcile.Result{}, errors.Wrap(err, "failed to create ManagedControlPlaneScope")
	}

	patchHelper, err := patch.NewHelper(pool, r.Client)
	if err != nil {
		return reconcile.Result{}, errors.Wrap(err, "init patch helper for AliCloudManagedMachinePool")
	}

	defer func() {
		if err := patchHelper.Patch(ctx, pool); err != nil && reterr == nil {
			reterr = err
		}
	}()

	ackService, err := acksvc.NewService(ctx, mcpScope)
	if err != nil {
		return reconcile.Result{}, errors.Wrap(err, "creating ACK service for node pool")
	}

	if !pool.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, ackService, pool)
	}

	return r.reconcileNormal(ctx, ackService, pool, machinePool.Spec.Replicas)
}

func (r *AliCloudManagedMachinePoolReconciler) reconcileNormal(ctx context.Context, ackService *acksvc.Service, pool *expinfrav1.AliCloudManagedMachinePool, replicas *int32) (ctrl.Result, error) {
	if controllerutil.AddFinalizer(pool, machinePoolFinalizer) {
		return reconcile.Result{Requeue: true}, nil
	}

	if err := ackService.ReconcileNodePool(ctx, pool, replicas); err != nil {
		return reconcile.Result{}, errors.Wrap(err, "reconciling ACK node pool")
	}

	if !pool.Status.Ready {
		return reconcile.Result{RequeueAfter: nodePoolReadyRequeueAfter}, nil
	}

	return reconcile.Result{}, nil
}

//nolint:unparam // ctrl.Result is always empty; signature matches reconcile entrypoint style.
func (r *AliCloudManagedMachinePoolReconciler) reconcileDelete(ctx context.Context, ackService *acksvc.Service, pool *expinfrav1.AliCloudManagedMachinePool) (ctrl.Result, error) {
	if !controllerutil.ContainsFinalizer(pool, machinePoolFinalizer) {
		return reconcile.Result{}, nil
	}

	if err := ackService.DeleteNodePool(ctx, pool); err != nil {
		return reconcile.Result{}, errors.Wrap(err, "deleting ACK node pool")
	}

	controllerutil.RemoveFinalizer(pool, machinePoolFinalizer)
	return reconcile.Result{}, nil
}

// SetupWithManager sets up the AliCloudManagedMachinePoolReconciler with the manager.
func (r *AliCloudManagedMachinePoolReconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager, options controller.Options) error {
	log := logger.FromContext(ctx)

	c, err := ctrl.NewControllerManagedBy(mgr).
		WithOptions(options).
		For(&expinfrav1.AliCloudManagedMachinePool{}).
		WithEventFilter(predicates.ResourceHasFilterLabel(mgr.GetScheme(), log.GetLogger(), r.WatchFilterValue)).
		Build(r)
	if err != nil {
		return errors.Wrap(err, "error creating AliCloudManagedMachinePool controller")
	}

	// Watch AliCloudManagedControlPlane and requeue owned machine pools when it changes.
	return c.Watch(
		source.Kind[client.Object](mgr.GetCache(), &ackv1beta2.AliCloudManagedControlPlane{},
			handler.EnqueueRequestsFromMapFunc(r.requeuePoolsForControlPlane(ctx, log)),
		))
}

func (r *AliCloudManagedMachinePoolReconciler) requeuePoolsForControlPlane(_ context.Context, log logger.Wrapper) handler.MapFunc {
	return func(ctx context.Context, o client.Object) []ctrl.Request {
		cp, ok := o.(*ackv1beta2.AliCloudManagedControlPlane)
		if !ok {
			klog.Errorf("Expected an AliCloudManagedControlPlane but got a %T", o)
			return nil
		}

		poolList := &expinfrav1.AliCloudManagedMachinePoolList{}
		if err := r.List(ctx, poolList,
			client.InNamespace(cp.Namespace),
			client.MatchingLabels{clusterv1.ClusterNameLabel: cp.Name}); err != nil {
			log.Error(err, "listing AliCloudManagedMachinePools for control plane")
			return nil
		}

		requests := make([]ctrl.Request, 0, len(poolList.Items))
		for _, p := range poolList.Items {
			requests = append(requests, ctrl.Request{
				NamespacedName: types.NamespacedName{
					Namespace: p.Namespace,
					Name:      p.Name,
				},
			})
		}

		log.Info(fmt.Sprintf("Enqueued %d AliCloudManagedMachinePool(s) for AliCloudManagedControlPlane", len(requests)),
			"controlplane", klog.KObj(cp))
		return requests
	}
}
