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
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/tools/record"
	"k8s.io/klog/v2"
	"k8s.io/utils/ptr"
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
	v1beta1conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"
	"sigs.k8s.io/cluster-api/util/predicates"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/scope"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services/ecs"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services/slb"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/logger"
)

const (
	// DefaultReconcilerRequeue is the default requeue interval.
	DefaultReconcilerRequeue = 30 * time.Second
)

// AliCloudMachineReconciler reconciles an AliCloudMachine object.
type AliCloudMachineReconciler struct {
	client.Client
	Recorder          record.EventRecorder
	ecsServiceFactory func(context.Context, scope.ECSScope) (services.ECSInterface, error)
	slbServiceFactory func(context.Context, scope.SLBScope) (services.SLBInterface, error)
	WatchFilterValue  string
}

// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudmachines,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=alicloudmachines/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=cluster.x-k8s.io,resources=machines;machines/status,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=events,verbs=get;list;watch;create;update;patch

func (r *AliCloudMachineReconciler) Reconcile(ctx context.Context, req ctrl.Request) (_ ctrl.Result, reterr error) {
	log := logger.FromContext(ctx)

	alicloudMachine := &infrav1.AliCloudMachine{}
	err := r.Get(ctx, req.NamespacedName, alicloudMachine)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return reconcile.Result{}, nil
		}
		return reconcile.Result{}, err
	}

	machine, err := util.GetOwnerMachine(ctx, r.Client, alicloudMachine.ObjectMeta)
	if err != nil {
		return reconcile.Result{}, err
	}
	if machine == nil {
		log.Info("Machine Controller has not yet set OwnerRef")
		return reconcile.Result{}, nil
	}

	log = log.WithValues("machine", klog.KObj(machine))

	cluster, err := util.GetClusterFromMetadata(ctx, r.Client, machine.ObjectMeta)
	if err != nil {
		log.Info("Machine is missing cluster label or cluster does not exist")
		return reconcile.Result{}, nil
	}

	if capiannotations.IsPaused(cluster, alicloudMachine) {
		log.Info("AliCloudMachine or owning Cluster is paused, not reconciling")
		return ctrl.Result{}, nil
	}

	alicloudCluster := &infrav1.AliCloudCluster{}
	alicloudClusterName := client.ObjectKey{
		Namespace: alicloudMachine.Namespace,
		Name:      cluster.Spec.InfrastructureRef.Name,
	}
	if err := r.Client.Get(ctx, alicloudClusterName, alicloudCluster); err != nil {
		log.Info("AliCloudCluster is not available yet")
		return reconcile.Result{}, nil
	}
	alicloudCluster.Default()

	clusterScope, err := scope.NewClusterScope(scope.ClusterScopeParams{
		Client:          r.Client,
		Logger:          log,
		Cluster:         cluster,
		AliCloudCluster: alicloudCluster,
		ControllerName:  "alicloudmachine",
	})
	if err != nil {
		return reconcile.Result{}, errors.Errorf("failed to create cluster scope: %+v", err)
	}

	machineScope, err := scope.NewMachineScope(scope.MachineScopeParams{
		Client:          r.Client,
		Logger:          log,
		Machine:         machine,
		AliCloudMachine: alicloudMachine,
		ClusterScope:    clusterScope,
	})
	if err != nil {
		return reconcile.Result{}, errors.Errorf("failed to create machine scope: %+v", err)
	}

	defer func() {
		if err := machineScope.Close(); err != nil && reterr == nil {
			reterr = err
		}
		if err := clusterScope.Close(); err != nil && reterr == nil {
			reterr = err
		}
	}()

	if !alicloudMachine.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, machineScope, clusterScope)
	}

	return r.reconcileNormal(ctx, machineScope, clusterScope)
}

func (r *AliCloudMachineReconciler) reconcileDelete(ctx context.Context, machineScope *scope.MachineScope, clusterScope *scope.ClusterScope) (ctrl.Result, error) {
	machineScope.Info("Reconciling AliCloudMachine delete")

	ecsSvc, err := r.getECSServiceForMachine(ctx, clusterScope)
	if err != nil {
		return ctrl.Result{}, err
	}
	slbSvc, err := r.getSLBServiceForMachine(ctx, clusterScope)
	if err != nil {
		return ctrl.Result{}, err
	}

	instance, err := r.findInstance(machineScope, ecsSvc)
	if err != nil {
		machineScope.Error(err, "failed to find instance")
		return ctrl.Result{}, err
	}

	if instance == nil {
		machineScope.Info("Unable to locate ECS instance by ID or tags")
		r.Recorder.Eventf(machineScope.AliCloudMachine, corev1.EventTypeWarning, "NoInstanceFound", "Unable to find matching ECS instance")
		controllerutil.RemoveFinalizer(machineScope.AliCloudMachine, infrav1.MachineFinalizer)
		return reconcile.Result{}, nil
	}

	machineScope.Info("ECS instance found matching deleted AliCloudMachine", "instance-id", instance.ID)

	if machineScope.IsControlPlane() {
		if err := slbSvc.DeregisterInstanceFromLoadBalancer(instance.ID); err != nil {
			machineScope.Error(err, "failed to deregister instance from SLB")
			r.Recorder.Eventf(machineScope.AliCloudMachine, corev1.EventTypeWarning, "FailedDetachSLB",
				"Failed to deregister instance %q from SLB: %v", instance.ID, err)
			return ctrl.Result{}, err
		}
		v1beta1conditions.MarkFalse(machineScope.AliCloudMachine, infrav1.SLBAttachedCondition, clusterv1beta1.DeletedReason, clusterv1beta1.ConditionSeverityInfo, "")
	}

	switch instance.State {
	case infrav1.InstanceStateStopping:
		machineScope.Info("ECS instance is stopping", "instance-id", instance.ID)
		return ctrl.Result{RequeueAfter: time.Minute}, nil
	case infrav1.InstanceStateDeleted:
		machineScope.Info("ECS instance already deleted", "instance-id", instance.ID)
		controllerutil.RemoveFinalizer(machineScope.AliCloudMachine, infrav1.MachineFinalizer)
		return reconcile.Result{}, nil
	default:
		machineScope.Info("Terminating ECS instance", "instance-id", instance.ID)

		v1beta1conditions.MarkFalse(machineScope.AliCloudMachine, infrav1.InstanceReadyCondition, clusterv1beta1.DeletingReason, clusterv1beta1.ConditionSeverityInfo, "")
		if err := machineScope.PatchObject(); err != nil {
			return ctrl.Result{}, err
		}

		if err := ecsSvc.TerminateInstance(instance.ID); err != nil {
			machineScope.Error(err, "failed to terminate instance")
			v1beta1conditions.MarkFalse(machineScope.AliCloudMachine, infrav1.InstanceReadyCondition, "DeletingFailed", clusterv1beta1.ConditionSeverityWarning, "%s", err.Error())
			r.Recorder.Eventf(machineScope.AliCloudMachine, corev1.EventTypeWarning, "FailedTerminate", "Failed to terminate instance %q: %v", instance.ID, err)
			return ctrl.Result{}, err
		}

		v1beta1conditions.MarkFalse(machineScope.AliCloudMachine, infrav1.InstanceReadyCondition, clusterv1beta1.DeletedReason, clusterv1beta1.ConditionSeverityInfo, "")
		machineScope.Info("ECS instance successfully terminated", "instance-id", instance.ID)
		r.Recorder.Eventf(machineScope.AliCloudMachine, corev1.EventTypeNormal, "SuccessfulTerminate", "Terminated instance %q", instance.ID)

		return ctrl.Result{RequeueAfter: time.Minute}, nil
	}
}

func (r *AliCloudMachineReconciler) reconcileNormal(ctx context.Context, machineScope *scope.MachineScope, clusterScope *scope.ClusterScope) (ctrl.Result, error) {
	machineScope.Info("Reconciling AliCloudMachine")

	// Wait for cluster infrastructure (CAPA checks Cluster.Status.Initialization.InfrastructureProvisioned;
	// Machine.Status.Initialization.InfrastructureProvisioned is set only after the infra machine has a provider ID).
	if !ptr.Deref(machineScope.ClusterScope().Cluster.Status.Initialization.InfrastructureProvisioned, false) {
		machineScope.Info("Cluster infrastructure is not ready yet")
		v1beta1conditions.MarkFalse(machineScope.AliCloudMachine, infrav1.InstanceReadyCondition, infrav1.WaitingForClusterInfrastructureReason, clusterv1beta1.ConditionSeverityInfo, "")
		return ctrl.Result{}, nil
	}

	if machineScope.Machine.Spec.Bootstrap.DataSecretName == nil {
		machineScope.Info("Bootstrap data secret reference is not yet available")
		v1beta1conditions.MarkFalse(machineScope.AliCloudMachine, infrav1.InstanceReadyCondition, infrav1.WaitingForBootstrapDataReason, clusterv1beta1.ConditionSeverityInfo, "")
		return ctrl.Result{}, nil
	}

	ecsSvc, err := r.getECSServiceForMachine(ctx, clusterScope)
	if err != nil {
		return ctrl.Result{}, err
	}

	instance, err := r.findInstance(machineScope, ecsSvc)
	if err != nil {
		machineScope.Error(err, "unable to find instance")
		v1beta1conditions.MarkUnknown(machineScope.AliCloudMachine, infrav1.InstanceReadyCondition, infrav1.InstanceNotFoundReason, "%s", err.Error())
		return ctrl.Result{}, err
	}

	alicloudMachine := machineScope.AliCloudMachine

	if controllerutil.AddFinalizer(alicloudMachine, infrav1.MachineFinalizer) {
		if err := machineScope.PatchObject(); err != nil {
			return reconcile.Result{}, err
		}
	}

	if instance == nil {
		if machineScope.HasFailed() {
			machineScope.Info("Error state detected, skipping reconciliation")
			return ctrl.Result{}, nil
		}
		v1beta1conditions.MarkFalse(machineScope.AliCloudMachine, infrav1.InstanceReadyCondition, infrav1.InstanceProvisionStartedReason, clusterv1beta1.ConditionSeverityInfo, "")
		if patchErr := machineScope.PatchObject(); patchErr != nil {
			machineScope.Error(patchErr, "failed to patch conditions")
			return ctrl.Result{}, patchErr
		}

		instance, err = r.createInstance(ctx, machineScope, clusterScope, ecsSvc)
		if err != nil {
			machineScope.Error(err, "unable to create instance")
			v1beta1conditions.MarkFalse(machineScope.AliCloudMachine, infrav1.InstanceReadyCondition, infrav1.InstanceProvisionFailedReason, clusterv1beta1.ConditionSeverityError, "%s", err.Error())
			return ctrl.Result{}, err
		}
	}

	// After we know the cloud instance, allow recovery from a stale failure (e.g. transient ECS "Starting"
	// misclassified before it was a known state). A bare HasFailed() gate before findInstance would skip forever.
	if machineScope.HasFailed() {
		if !infrav1.InstanceRunningStates.Has(string(instance.State)) {
			machineScope.Info("Error state detected, skipping reconciliation")
			return ctrl.Result{}, nil
		}
		machineScope.ClearFailure()
	}

	machineScope.SetProviderID(instance.ID, instance.AvailabilityZone)
	machineScope.SetInstanceID(instance.ID)

	existingInstanceState := machineScope.GetInstanceState()
	machineScope.SetInstanceState(instance.State)

	if existingInstanceState == nil || *existingInstanceState != instance.State {
		machineScope.Info("ECS instance state changed", "state", instance.State, "instance-id", instance.ID)
	}

	shouldRequeue := false
	switch instance.State {
	case infrav1.InstanceStatePending, infrav1.InstanceStateStarting:
		machineScope.ClearFailure()
		machineScope.SetNotReady()
		shouldRequeue = true
		v1beta1conditions.MarkFalse(machineScope.AliCloudMachine, infrav1.InstanceReadyCondition, infrav1.InstanceNotReadyReason, clusterv1beta1.ConditionSeverityWarning, "")
	case infrav1.InstanceStateStopping, infrav1.InstanceStateStopped:
		machineScope.SetNotReady()
		// Requeue: ECS briefly reports Stopped immediately after RunInstances before
		// transitioning to Starting → Running.  Without requeue the machine stays
		// stuck even after the instance reaches Running.
		shouldRequeue = true
		v1beta1conditions.MarkFalse(machineScope.AliCloudMachine, infrav1.InstanceReadyCondition, infrav1.InstanceStoppedReason, clusterv1beta1.ConditionSeverityError, "")
	case infrav1.InstanceStateRunning:
		machineScope.ClearFailure()
		machineScope.SetReady()
		v1beta1conditions.MarkTrue(machineScope.AliCloudMachine, infrav1.InstanceReadyCondition)
	case infrav1.InstanceStateDeleted:
		machineScope.SetNotReady()
		machineScope.Info("Unexpected ECS instance termination", "state", instance.State, "instance-id", instance.ID)
		r.Recorder.Eventf(machineScope.AliCloudMachine, corev1.EventTypeWarning, "InstanceUnexpectedTermination", "Unexpected ECS instance termination")
		v1beta1conditions.MarkFalse(machineScope.AliCloudMachine, infrav1.InstanceReadyCondition, infrav1.InstanceTerminatedReason, clusterv1beta1.ConditionSeverityError, "")
	default:
		machineScope.SetNotReady()
		machineScope.Info("ECS instance state is undefined", "state", instance.State, "instance-id", instance.ID)
		r.Recorder.Eventf(machineScope.AliCloudMachine, corev1.EventTypeWarning, "InstanceUnhandledState", "ECS instance state is undefined")
		machineScope.SetFailureReason("UpdateError")
		machineScope.SetFailureMessage(errors.Errorf("ECS instance state %q is undefined", instance.State).Error())
		v1beta1conditions.MarkUnknown(machineScope.AliCloudMachine, infrav1.InstanceReadyCondition, "", "")
	}

	if machineScope.InstanceIsInKnownState() {
		if err := r.reconcileLBAttachment(ctx, machineScope, clusterScope, instance); err != nil {
			machineScope.Error(err, "failed to reconcile LB attachment")
			return ctrl.Result{}, err
		}
	}

	if machineScope.InstanceIsOperational() {
		machineScope.SetAddresses(instance.Addresses)
	}

	if instance.State == infrav1.InstanceStateDeleted {
		machineScope.SetFailureReason("UpdateError")
		machineScope.SetFailureMessage(errors.Errorf("ECS instance state %q is unexpected", instance.State).Error())
	}

	machineScope.Info("Done reconciling AliCloudMachine", "instance-id", instance.ID)
	if shouldRequeue {
		return ctrl.Result{RequeueAfter: DefaultReconcilerRequeue}, nil
	}
	return ctrl.Result{}, nil
}

func (r *AliCloudMachineReconciler) findInstance(machineScope *scope.MachineScope, ecsSvc services.ECSInterface) (*infrav1.Instance, error) {
	pid, err := scope.NewProviderID(machineScope.GetProviderID())
	if err != nil {
		if !errors.Is(err, scope.ErrEmptyProviderID) {
			return nil, errors.Wrapf(err, "failed to parse Spec.ProviderID")
		}
		if ecsSvc == nil {
			return nil, nil
		}
		instance, err := ecsSvc.GetRunningInstanceByTags(machineScope)
		if err != nil {
			return nil, errors.Wrapf(err, "failed to query AliCloudMachine instance by tags")
		}
		return instance, nil
	}

	if ecsSvc == nil {
		return nil, nil
	}

	instance, err := ecsSvc.InstanceIfExists(ptr.To(pid.ID()))
	if err != nil {
		return nil, err
	}
	return instance, nil
}

func (r *AliCloudMachineReconciler) createInstance(ctx context.Context, machineScope *scope.MachineScope, _ *scope.ClusterScope, ecsSvc services.ECSInterface) (*infrav1.Instance, error) {
	machineScope.Info("Creating ECS instance")

	userData, err := machineScope.GetRawBootstrapData()
	if err != nil {
		r.Recorder.Eventf(machineScope.AliCloudMachine, corev1.EventTypeWarning, "FailedGetBootstrapData", err.Error())
		return nil, err
	}

	instance, err := ecsSvc.CreateInstance(ctx, machineScope, userData)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create ECS instance")
	}

	return instance, nil
}

func (r *AliCloudMachineReconciler) reconcileLBAttachment(ctx context.Context, machineScope *scope.MachineScope, clusterScope *scope.ClusterScope, instance *infrav1.Instance) error {
	if !machineScope.IsControlPlane() {
		return nil
	}

	slbSvc, err := r.getSLBServiceForMachine(ctx, clusterScope)
	if err != nil {
		return err
	}

	if machineScope.AliCloudMachineIsDeleted() || machineScope.MachineIsDeleted() || !machineScope.InstanceIsRunning() {
		if err := slbSvc.DeregisterInstanceFromLoadBalancer(instance.ID); err != nil {
			r.Recorder.Eventf(machineScope.AliCloudMachine, corev1.EventTypeWarning, "FailedDetachSLB",
				"Failed to deregister instance %q from SLB: %v", instance.ID, err)
			v1beta1conditions.MarkFalse(machineScope.AliCloudMachine, infrav1.SLBAttachedCondition, "DetachFailed", clusterv1beta1.ConditionSeverityError, "%s", err.Error())
			return errors.Wrapf(err, "could not deregister instance %q from SLB", instance.ID)
		}
		return nil
	}

	registered, err := slbSvc.IsInstanceRegisteredWithLoadBalancer(instance.ID)
	if err != nil {
		return errors.Wrapf(err, "failed to check SLB registration for instance %q", instance.ID)
	}
	if registered {
		return nil
	}

	if err := slbSvc.RegisterInstanceWithLoadBalancer(instance.ID); err != nil {
		r.Recorder.Eventf(machineScope.AliCloudMachine, corev1.EventTypeWarning, "FailedAttachSLB",
			"Failed to register instance %q with SLB: %v", instance.ID, err)
		v1beta1conditions.MarkFalse(machineScope.AliCloudMachine, infrav1.SLBAttachedCondition, "AttachFailed", clusterv1beta1.ConditionSeverityError, "%s", err.Error())
		return errors.Wrapf(err, "could not register instance %q with SLB", instance.ID)
	}

	r.Recorder.Eventf(machineScope.AliCloudMachine, corev1.EventTypeNormal, "SuccessfulAttachSLB",
		"Control plane instance %q registered with SLB", instance.ID)
	v1beta1conditions.MarkTrue(machineScope.AliCloudMachine, infrav1.SLBAttachedCondition)
	return nil
}

func (r *AliCloudMachineReconciler) getECSServiceForMachine(ctx context.Context, scope *scope.ClusterScope) (services.ECSInterface, error) {
	if r.ecsServiceFactory != nil {
		return r.ecsServiceFactory(ctx, scope)
	}
	return ecs.NewService(ctx, scope)
}

func (r *AliCloudMachineReconciler) getSLBServiceForMachine(ctx context.Context, scope *scope.ClusterScope) (services.SLBInterface, error) {
	if r.slbServiceFactory != nil {
		return r.slbServiceFactory(ctx, scope)
	}
	return slb.NewService(ctx, scope)
}

func (r *AliCloudMachineReconciler) SetupWithManager(ctx context.Context, mgr ctrl.Manager, options controller.Options) error {
	log := logger.FromContext(ctx)
	aliCloudClusterToAliCloudMachines := r.aliCloudClusterToAliCloudMachines(log)

	c, err := ctrl.NewControllerManagedBy(mgr).
		WithOptions(options).
		For(&infrav1.AliCloudMachine{}).
		Watches(
			&clusterv1.Machine{},
			handler.EnqueueRequestsFromMapFunc(util.MachineToInfrastructureMapFunc(infrav1.GroupVersion.WithKind("AliCloudMachine"))),
		).
		Watches(
			&infrav1.AliCloudCluster{},
			handler.EnqueueRequestsFromMapFunc(aliCloudClusterToAliCloudMachines),
		).
		WithEventFilter(predicates.ResourceHasFilterLabel(mgr.GetScheme(), log.GetLogger(), r.WatchFilterValue)).
		Build(r)
	if err != nil {
		return err
	}

	requeueForUnpausedCluster := r.requeueAliCloudMachinesForUnpausedCluster(log)
	return c.Watch(
		source.Kind[client.Object](mgr.GetCache(), &clusterv1.Cluster{},
			handler.EnqueueRequestsFromMapFunc(requeueForUnpausedCluster),
			predicates.ClusterPausedTransitionsOrInfrastructureProvisioned(mgr.GetScheme(), log.GetLogger()),
		))
}

func (r *AliCloudMachineReconciler) aliCloudClusterToAliCloudMachines(log logger.Wrapper) handler.MapFunc {
	return func(ctx context.Context, o client.Object) []ctrl.Request {
		c, ok := o.(*infrav1.AliCloudCluster)
		if !ok {
			klog.Errorf("Expected an AliCloudCluster but got a %T", o)
			return nil
		}

		if !c.ObjectMeta.DeletionTimestamp.IsZero() {
			return nil
		}

		cluster, err := util.GetOwnerCluster(ctx, r.Client, c.ObjectMeta)
		if err != nil || cluster == nil {
			return nil
		}

		return r.requestsForCluster(log, cluster.Namespace, cluster.Name)
	}
}

func (r *AliCloudMachineReconciler) requeueAliCloudMachinesForUnpausedCluster(log logger.Wrapper) handler.MapFunc {
	return func(ctx context.Context, o client.Object) []ctrl.Request {
		c, ok := o.(*clusterv1.Cluster)
		if !ok {
			klog.Errorf("Expected a Cluster but got a %T", o)
			return nil
		}

		if !c.ObjectMeta.DeletionTimestamp.IsZero() {
			return nil
		}

		return r.requestsForCluster(log, c.Namespace, c.Name)
	}
}

func (r *AliCloudMachineReconciler) requestsForCluster(log logger.Wrapper, namespace, name string) []ctrl.Request {
	labels := map[string]string{clusterv1.ClusterNameLabel: name}
	machineList := &clusterv1.MachineList{}
	if err := r.Client.List(context.TODO(), machineList, client.InNamespace(namespace), client.MatchingLabels(labels)); err != nil {
		log.Error(err, "Failed to get owned Machines, skipping mapping.")
		return nil
	}

	result := make([]ctrl.Request, 0, len(machineList.Items))
	for _, m := range machineList.Items {
		if m.Spec.InfrastructureRef.Kind != "AliCloudMachine" {
			continue
		}
		if m.Spec.InfrastructureRef.Name == "" {
			continue
		}
		result = append(result, ctrl.Request{NamespacedName: client.ObjectKey{Namespace: m.Namespace, Name: m.Spec.InfrastructureRef.Name}})
	}
	return result
}
