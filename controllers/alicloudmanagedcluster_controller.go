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

	"github.com/pkg/errors"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"k8s.io/klog/v2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/source"

	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util"
	capiannotations "sigs.k8s.io/cluster-api/util/annotations"
	"sigs.k8s.io/cluster-api/util/patch"
	"sigs.k8s.io/cluster-api/util/predicates"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	ackv1beta2 "sigs.k8s.io/cluster-api-provider-alicloud/v2/controlplane/ack/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/logger"
)

// AliCloudManagedClusterReconciler reconciles AliCloudManagedCluster objects.
// This is a thin reconciler that mirrors endpoint and failure domain information
// from the referenced AliCloudManagedControlPlane into the infrastructure cluster object.
// It does not call any ACK APIs directly.
type AliCloudManagedClusterReconciler struct {
	client.Client
	Recorder         record.EventRecorder
	WatchFilterValue string
}

// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudmanagedclusters,verbs=get;list;watch;update;patch;delete
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudmanagedclusters/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=controlplane.cluster.x-k8s.io,resources=alicloudmanagedcontrolplanes,verbs=get;list;watch
// +kubebuilder:rbac:groups=cluster.x-k8s.io,resources=clusters;clusters/status,verbs=get;list;watch

func (r *AliCloudManagedClusterReconciler) Reconcile(ctx context.Context, req ctrl.Request) (_ ctrl.Result, reterr error) {
	log := logger.FromContext(ctx)

	managedCluster := &infrav1.AliCloudManagedCluster{}
	if err := r.Get(ctx, req.NamespacedName, managedCluster); err != nil {
		if apierrors.IsNotFound(err) {
			return reconcile.Result{}, nil
		}
		return reconcile.Result{}, err
	}

	cluster, err := util.GetOwnerCluster(ctx, r.Client, managedCluster.ObjectMeta)
	if err != nil {
		return reconcile.Result{}, err
	}
	if cluster == nil {
		log.Info("Cluster Controller has not yet set OwnerRef")
		return reconcile.Result{}, nil
	}

	log = log.WithValues("cluster", klog.KObj(cluster))

	if capiannotations.IsPaused(cluster, managedCluster) {
		log.Info("AliCloudManagedCluster or owning Cluster is paused, not reconciling")
		return ctrl.Result{}, nil
	}

	if !cluster.Spec.ControlPlaneRef.IsDefined() {
		log.Info("Cluster has no control plane ref, not reconciling")
		return ctrl.Result{}, nil
	}

	controlPlane := &ackv1beta2.AliCloudManagedControlPlane{}
	controlPlaneKey := types.NamespacedName{
		Namespace: cluster.Namespace,
		Name:      cluster.Spec.ControlPlaneRef.Name,
	}
	if err := r.Get(ctx, controlPlaneKey, controlPlane); err != nil {
		if apierrors.IsNotFound(err) {
			log.Info("AliCloudManagedControlPlane not found, will retry")
			return reconcile.Result{}, nil
		}
		return reconcile.Result{}, errors.Wrap(err, "getting AliCloudManagedControlPlane")
	}

	patchHelper, err := patch.NewHelper(managedCluster, r.Client)
	if err != nil {
		return reconcile.Result{}, errors.Wrap(err, "init patch helper")
	}

	defer func() {
		if err := patchHelper.Patch(ctx, managedCluster); err != nil && reterr == nil {
			reterr = err
		}
	}()

	// Mirror values from control plane to managed cluster.
	managedCluster.Status.Ready = controlPlane.Status.Ready
	managedCluster.Spec.ControlPlaneEndpoint = controlPlane.Spec.ControlPlaneEndpoint
	managedCluster.Status.FailureDomains = controlPlane.Status.FailureDomains
	// Satisfy the CAPI v1beta2 InfrastructureCluster contract.
	managedCluster.Status.Initialization.Provisioned = controlPlane.Status.Ready

	log.Info("Reconciled AliCloudManagedCluster",
		"ready", managedCluster.Status.Ready,
		"endpoint", fmt.Sprintf("%s:%d",
			managedCluster.Spec.ControlPlaneEndpoint.Host,
			managedCluster.Spec.ControlPlaneEndpoint.Port))

	return reconcile.Result{}, nil
}

// SetupWithManager sets up the AliCloudManagedClusterReconciler with the manager.
func (r *AliCloudManagedClusterReconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager, options controller.Options) error {
	log := logger.FromContext(ctx)

	c, err := ctrl.NewControllerManagedBy(mgr).
		WithOptions(options).
		For(&infrav1.AliCloudManagedCluster{}).
		WithEventFilter(predicates.ResourceHasFilterLabel(mgr.GetScheme(), log.GetLogger(), r.WatchFilterValue)).
		Build(r)
	if err != nil {
		return errors.Wrap(err, "error creating AliCloudManagedCluster controller")
	}

	// Watch AliCloudManagedControlPlane and enqueue the referencing AliCloudManagedCluster.
	return c.Watch(
		source.Kind[client.Object](mgr.GetCache(), &ackv1beta2.AliCloudManagedControlPlane{},
			handler.EnqueueRequestsFromMapFunc(r.requeueAliCloudManagedClusterForControlPlane(ctx, log)),
		))
}

func (r *AliCloudManagedClusterReconciler) requeueAliCloudManagedClusterForControlPlane(_ context.Context, log logger.Wrapper) handler.MapFunc {
	return func(ctx context.Context, o client.Object) []ctrl.Request {
		cp, ok := o.(*ackv1beta2.AliCloudManagedControlPlane)
		if !ok {
			klog.Errorf("Expected an AliCloudManagedControlPlane but got a %T", o)
			return nil
		}

		// Find the Cluster that owns this control plane.
		clusterList := &clusterv1.ClusterList{}
		if err := r.List(ctx, clusterList, client.InNamespace(cp.Namespace)); err != nil {
			log.Error(err, "listing Clusters for AliCloudManagedControlPlane requeue")
			return nil
		}

		for _, cluster := range clusterList.Items {
			if cluster.Spec.ControlPlaneRef.Name == cp.Name &&
				cluster.Spec.ControlPlaneRef.Kind == ackv1beta2.AliCloudManagedControlPlaneKind {
				if cluster.Spec.InfrastructureRef.IsDefined() {
					return []ctrl.Request{
						{NamespacedName: types.NamespacedName{
							Namespace: cluster.Namespace,
							Name:      cluster.Spec.InfrastructureRef.Name,
						}},
					}
				}
			}
		}
		return nil
	}
}
