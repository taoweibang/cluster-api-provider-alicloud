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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	controlplanev1 "sigs.k8s.io/cluster-api/api/controlplane/kubeadm/v1beta2"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util"
	"sigs.k8s.io/cluster-api/util/predicates"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/logger"
)

const (
	alicloudMachineTemplateKind = "AliCloudMachineTemplate"
)

// AliCloudMachineTemplateReconciler reconciles AliCloudMachineTemplate objects.
// It populates capacity information for autoscaling from zero support.
type AliCloudMachineTemplateReconciler struct {
	client.Client
	WatchFilterValue string
}

// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudmachinetemplates,verbs=get;list;watch
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudmachinetemplates/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudclusters,verbs=get;list;watch
// +kubebuilder:rbac:groups=cluster.x-k8s.io,resources=clusters,verbs=get;list;watch
// +kubebuilder:rbac:groups=cluster.x-k8s.io,resources=machinedeployments;machinesets,verbs=get;list;watch
// +kubebuilder:rbac:groups=controlplane.cluster.x-k8s.io,resources=kubeadmcontrolplanes,verbs=get;list;watch

func (r *AliCloudMachineTemplateReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logger.FromContext(ctx)

	alicloudMachineTemplate := &infrav1.AliCloudMachineTemplate{}
	if err := r.Get(ctx, req.NamespacedName, alicloudMachineTemplate); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	instanceType := alicloudMachineTemplate.Spec.Template.Spec.InstanceType
	if instanceType == "" {
		return ctrl.Result{}, nil
	}

	cluster, err := util.GetOwnerCluster(ctx, r.Client, alicloudMachineTemplate.ObjectMeta)
	if err != nil {
		return ctrl.Result{}, err
	}
	if cluster == nil {
		return ctrl.Result{}, nil
	}

	log.Info("Reconciling AliCloudMachineTemplate capacity", "instanceType", instanceType)

	// Capacity and nodeInfo population will be implemented once ECS SDK
	// DescribeInstanceTypes integration is complete.
	// For now, this controller watches the resource and is ready for extension.

	return ctrl.Result{}, nil
}

func (r *AliCloudMachineTemplateReconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager, options controller.Options) error {
	log := logger.FromContext(ctx)

	b := ctrl.NewControllerManagedBy(mgr).
		For(&infrav1.AliCloudMachineTemplate{}).
		WithOptions(options).
		WithEventFilter(predicates.ResourceNotPausedAndHasFilterLabel(mgr.GetScheme(), log.GetLogger(), r.WatchFilterValue)).
		Watches(
			&clusterv1.MachineDeployment{},
			handler.EnqueueRequestsFromMapFunc(r.machineDeploymentToTemplate),
			builder.WithPredicates(resourceCreatedPredicate),
		).
		Watches(
			&clusterv1.MachineSet{},
			handler.EnqueueRequestsFromMapFunc(r.machineSetToTemplate),
			builder.WithPredicates(resourceCreatedPredicate),
		)

	if _, err := mgr.GetRESTMapper().RESTMapping(
		schema.GroupKind{Group: controlplanev1.GroupVersion.Group, Kind: "KubeadmControlPlane"},
		controlplanev1.GroupVersion.Version,
	); err == nil {
		b = b.Watches(
			&controlplanev1.KubeadmControlPlane{},
			handler.EnqueueRequestsFromMapFunc(r.kubeadmControlPlaneToTemplate),
			builder.WithPredicates(resourceCreatedPredicate),
		)
	}

	_, err := b.Build(r)
	return err
}

func (r *AliCloudMachineTemplateReconciler) kubeadmControlPlaneToTemplate(_ context.Context, o client.Object) []ctrl.Request {
	kcp, ok := o.(*controlplanev1.KubeadmControlPlane)
	if !ok {
		return nil
	}

	if kcp.Spec.MachineTemplate.Spec.InfrastructureRef.Kind != alicloudMachineTemplateKind {
		return nil
	}

	return []ctrl.Request{{
		NamespacedName: client.ObjectKey{
			Namespace: kcp.Namespace,
			Name:      kcp.Spec.MachineTemplate.Spec.InfrastructureRef.Name,
		},
	}}
}

func (r *AliCloudMachineTemplateReconciler) machineDeploymentToTemplate(_ context.Context, o client.Object) []ctrl.Request {
	md, ok := o.(*clusterv1.MachineDeployment)
	if !ok {
		return nil
	}

	if md.Spec.Template.Spec.InfrastructureRef.Kind != alicloudMachineTemplateKind {
		return nil
	}

	return []ctrl.Request{{
		NamespacedName: client.ObjectKey{
			Namespace: md.Namespace,
			Name:      md.Spec.Template.Spec.InfrastructureRef.Name,
		},
	}}
}

func (r *AliCloudMachineTemplateReconciler) machineSetToTemplate(_ context.Context, o client.Object) []ctrl.Request {
	ms, ok := o.(*clusterv1.MachineSet)
	if !ok {
		return nil
	}

	if ms.Spec.Template.Spec.InfrastructureRef.Kind != alicloudMachineTemplateKind {
		return nil
	}

	return []ctrl.Request{{
		NamespacedName: client.ObjectKey{
			Namespace: ms.Namespace,
			Name:      ms.Spec.Template.Spec.InfrastructureRef.Name,
		},
	}}
}

var resourceCreatedPredicate = predicate.Funcs{
	CreateFunc:  func(e event.CreateEvent) bool { return true },
	UpdateFunc:  func(e event.UpdateEvent) bool { return false },
	DeleteFunc:  func(e event.DeleteEvent) bool { return false },
	GenericFunc: func(e event.GenericEvent) bool { return true },
}
