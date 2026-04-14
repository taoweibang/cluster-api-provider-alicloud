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

// Package controlleridentitycreator provides a reconciler that auto-creates the
// AliCloudClusterControllerIdentity singleton when a cluster (or ACK control plane)
// references it directly or via AliCloudClusterRoleIdentity.sourceIdentityRef.
package controlleridentitycreator

import (
	"context"

	"github.com/go-logr/logr"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"sigs.k8s.io/cluster-api/util/predicates"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	ackv1beta2 "sigs.k8s.io/cluster-api-provider-alicloud/v2/controlplane/ack/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/feature"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/logger"
)

// AliCloudControllerIdentityReconciler ensures the AliCloudClusterControllerIdentity
// singleton exists when an AliCloudCluster or AliCloudManagedControlPlane uses it.
type AliCloudControllerIdentityReconciler struct {
	client.Client
	Log              logr.Logger
	WatchFilterValue string
}

// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudclustercontrolleridentities,verbs=get;list;watch;create
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudclusterroleidentities,verbs=get;list;watch

func (r *AliCloudControllerIdentityReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logger.FromContext(ctx)

	var identityRef *infrav1.AliCloudIdentityReference

	alicloudCluster := &infrav1.AliCloudCluster{}
	clusterFound := true
	err := r.Get(ctx, req.NamespacedName, alicloudCluster)
	if err != nil {
		if !apierrors.IsNotFound(err) {
			return reconcile.Result{}, err
		}
		log.V(4).Info("AliCloudCluster not found, trying AliCloudManagedControlPlane")
		clusterFound = false
	} else {
		identityRef = alicloudCluster.Spec.IdentityRef
	}

	if !clusterFound && feature.Gates.Enabled(feature.ACK) {
		controlPlane := &ackv1beta2.AliCloudManagedControlPlane{}
		if err := r.Client.Get(ctx, req.NamespacedName, controlPlane); err != nil {
			if apierrors.IsNotFound(err) {
				return ctrl.Result{}, nil
			}
			return reconcile.Result{}, err
		}
		identityRef = controlPlane.Spec.IdentityRef
	}

	if identityRef == nil {
		log.Info("IdentityRef is nil, skipping reconciliation")
		return ctrl.Result{Requeue: true}, nil
	}

	switch identityRef.Kind {
	case infrav1.ClusterStaticIdentityKind:
		return ctrl.Result{}, nil
	case infrav1.ClusterRoleIdentityKind:
		roleIdentity := &infrav1.AliCloudClusterRoleIdentity{}
		if err := r.Get(ctx, types.NamespacedName{Name: identityRef.Name}, roleIdentity); err != nil {
			if apierrors.IsNotFound(err) {
				return ctrl.Result{Requeue: true}, nil
			}
			return ctrl.Result{}, err
		}
		if controllerIdentitySingletonRequired(roleIdentity.Spec.SourceIdentityRef) {
			return r.ensureDefaultControllerIdentity(ctx)
		}
		return ctrl.Result{}, nil
	case infrav1.ControllerIdentityKind:
		return r.ensureDefaultControllerIdentity(ctx)
	default:
		return ctrl.Result{}, nil
	}
}

// controllerIdentitySingletonRequired reports whether resolving credentials will
// require the cluster-scoped AliCloudClusterControllerIdentity named "default"
// (e.g. AliCloudClusterRoleIdentity.sourceIdentityRef → controller identity).
func controllerIdentitySingletonRequired(ref *infrav1.AliCloudIdentityReference) bool {
	if ref == nil {
		return false
	}
	return ref.Kind == infrav1.ControllerIdentityKind && ref.Name == infrav1.AliCloudClusterControllerIdentityName
}

func (r *AliCloudControllerIdentityReconciler) ensureDefaultControllerIdentity(ctx context.Context) (ctrl.Result, error) {
	log := logger.FromContext(ctx)
	controllerIdentity := &infrav1.AliCloudClusterControllerIdentity{}
	err := r.Get(ctx, types.NamespacedName{Name: infrav1.AliCloudClusterControllerIdentityName}, controllerIdentity)
	if err == nil {
		return ctrl.Result{}, nil
	}
	if apierrors.IsNotFound(err) {
		log.Info("AliCloudClusterControllerIdentity not found, creating singleton")
		controllerIdentity = &infrav1.AliCloudClusterControllerIdentity{
			TypeMeta: metav1.TypeMeta{
				APIVersion: infrav1.GroupVersion.String(),
				Kind:       string(infrav1.ControllerIdentityKind),
			},
			ObjectMeta: metav1.ObjectMeta{
				Name: infrav1.AliCloudClusterControllerIdentityName,
			},
			Spec: infrav1.AliCloudClusterControllerIdentitySpec{
				AliCloudClusterIdentitySpec: infrav1.AliCloudClusterIdentitySpec{
					AllowedNamespaces: &infrav1.AllowedNamespaces{},
				},
			},
		}
		if err := r.Create(ctx, controllerIdentity); err != nil {
			if apierrors.IsAlreadyExists(err) {
				return reconcile.Result{}, nil
			}
			return reconcile.Result{}, err
		}
		return reconcile.Result{}, nil
	}
	return reconcile.Result{}, err
}

func (r *AliCloudControllerIdentityReconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager, options controller.Options) error {
	c := ctrl.NewControllerManagedBy(mgr).
		For(&infrav1.AliCloudCluster{}).
		Named("alicloudcontrolleridentity").
		WithOptions(options).
		WithEventFilter(predicates.ResourceNotPausedAndHasFilterLabel(mgr.GetScheme(), logger.FromContext(ctx).GetLogger(), r.WatchFilterValue))

	if feature.Gates.Enabled(feature.ACK) {
		c.Watches(
			&ackv1beta2.AliCloudManagedControlPlane{},
			handler.EnqueueRequestsFromMapFunc(r.managedControlPlaneMap),
		)
	}

	return c.Complete(r)
}

func (r *AliCloudControllerIdentityReconciler) managedControlPlaneMap(_ context.Context, o client.Object) []ctrl.Request {
	controlPlane, ok := o.(*ackv1beta2.AliCloudManagedControlPlane)
	if !ok {
		klog.Errorf("Expected AliCloudManagedControlPlane but got %T", o)
		return nil
	}

	return []ctrl.Request{
		{
			NamespacedName: types.NamespacedName{
				Name:      controlPlane.Name,
				Namespace: controlPlane.Namespace,
			},
		},
	}
}
