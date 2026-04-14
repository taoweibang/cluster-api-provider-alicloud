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

package scope

import (
	"context"

	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	capiutil "sigs.k8s.io/cluster-api/util"
	"sigs.k8s.io/cluster-api/util/patch"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/logger"
)

// MachineScopeParams defines the input parameters used to create a new MachineScope.
type MachineScopeParams struct {
	Client          client.Client
	Logger          logger.Wrapper
	Machine         *clusterv1.Machine
	AliCloudMachine *infrav1.AliCloudMachine
	ClusterScope    *ClusterScope
}

// MachineScope defines a scope for machine operations.
type MachineScope struct {
	logger.Wrapper
	client       client.Client
	patchHelper  *patch.Helper
	clusterScope *ClusterScope

	Machine         *clusterv1.Machine
	AliCloudMachine *infrav1.AliCloudMachine
}

// NewMachineScope creates a new MachineScope.
func NewMachineScope(params MachineScopeParams) (*MachineScope, error) {
	if params.Machine == nil {
		return nil, errors.New("failed to generate new scope from nil Machine")
	}
	if params.AliCloudMachine == nil {
		return nil, errors.New("failed to generate new scope from nil AliCloudMachine")
	}

	helper, err := patch.NewHelper(params.AliCloudMachine, params.Client)
	if err != nil {
		return nil, errors.Wrap(err, "failed to init patch helper")
	}

	return &MachineScope{
		Wrapper:         params.Logger,
		client:          params.Client,
		patchHelper:     helper,
		clusterScope:    params.ClusterScope,
		Machine:         params.Machine,
		AliCloudMachine: params.AliCloudMachine,
	}, nil
}

// Name returns the AliCloudMachine name.
func (m *MachineScope) Name() string {
	return m.AliCloudMachine.Name
}

// Namespace returns the namespace.
func (m *MachineScope) Namespace() string {
	return m.AliCloudMachine.Namespace
}

// ClusterScope returns the cluster scope.
func (m *MachineScope) ClusterScope() *ClusterScope {
	return m.clusterScope
}

// Region returns the region.
func (m *MachineScope) Region() string {
	return m.clusterScope.Region()
}

// ProviderID returns the provider ID.
func (m *MachineScope) ProviderID() *string {
	return m.AliCloudMachine.Spec.ProviderID
}

// SetProviderID sets the provider ID in CCM-compatible format: alicloud://<region>.<instanceID>.
// The cloud-provider-alibaba-cloud CCM parses this via NodeFromProviderID which expects
// "alicloud://<region>.<instanceID>" (dot-separated, not zone/instanceID).
func (m *MachineScope) SetProviderID(instanceID, _ string) {
	providerID := "alicloud://" + m.Region() + "." + instanceID
	m.AliCloudMachine.Spec.ProviderID = &providerID
}

// InstanceID returns the instance ID.
func (m *MachineScope) InstanceID() *string {
	return m.AliCloudMachine.Spec.InstanceID
}

// SetInstanceID sets the instance ID.
func (m *MachineScope) SetInstanceID(instanceID string) {
	m.AliCloudMachine.Spec.InstanceID = &instanceID
}

// SetReady sets the ready status.
func (m *MachineScope) SetReady() {
	m.AliCloudMachine.Status.Ready = true
	m.AliCloudMachine.Status.Initialization.Provisioned = true
}

// SetNotReady sets the not ready status.
func (m *MachineScope) SetNotReady() {
	m.AliCloudMachine.Status.Ready = false
	m.AliCloudMachine.Status.Initialization.Provisioned = false
}

// SetInstanceState sets the instance state.
func (m *MachineScope) SetInstanceState(state infrav1.InstanceState) {
	m.AliCloudMachine.Status.InstanceState = &state
}

// SetFailureMessage sets the failure message.
func (m *MachineScope) SetFailureMessage(msg string) {
	m.AliCloudMachine.Status.FailureMessage = &msg
}

// SetFailureReason sets the failure reason.
func (m *MachineScope) SetFailureReason(reason string) {
	m.AliCloudMachine.Status.FailureReason = &reason
}

// ClearFailure clears terminal failure markers so reconciliation can resume after a transient misclassification.
func (m *MachineScope) ClearFailure() {
	m.AliCloudMachine.Status.FailureReason = nil
	m.AliCloudMachine.Status.FailureMessage = nil
}

// AdditionalTags returns the machine's additional tags merged with cluster tags.
func (m *MachineScope) AdditionalTags() infrav1.Tags {
	tags := m.clusterScope.AdditionalTags()
	for k, v := range m.AliCloudMachine.Spec.AdditionalTags {
		tags[k] = v
	}
	return tags
}

// PatchObject persists the machine spec and status.
func (m *MachineScope) PatchObject() error {
	return m.patchHelper.Patch(
		context.TODO(),
		m.AliCloudMachine,
	)
}

// Close closes the current scope persisting the machine configuration and status.
func (m *MachineScope) Close() error {
	return m.PatchObject()
}

// IsControlPlane returns true if the machine is a control plane node.
// CAPI sets cluster.x-k8s.io/control-plane with an empty string value; key presence matters, not the value.
func (m *MachineScope) IsControlPlane() bool {
	return capiutil.IsControlPlaneMachine(m.Machine)
}

// GetProviderID returns the provider ID from the AliCloudMachine spec.
func (m *MachineScope) GetProviderID() string {
	if m.AliCloudMachine.Spec.ProviderID != nil {
		return *m.AliCloudMachine.Spec.ProviderID
	}
	return ""
}

// GetInstanceID returns the instance ID.
func (m *MachineScope) GetInstanceID() *string {
	return m.AliCloudMachine.Spec.InstanceID
}

// GetInstanceState returns the instance state.
func (m *MachineScope) GetInstanceState() *infrav1.InstanceState {
	return m.AliCloudMachine.Status.InstanceState
}

// SetAddresses sets the machine addresses.
func (m *MachineScope) SetAddresses(addrs []clusterv1beta1.MachineAddress) {
	m.AliCloudMachine.Status.Addresses = addrs
}

// HasFailed returns true if the machine has failed.
func (m *MachineScope) HasFailed() bool {
	return m.AliCloudMachine.Status.FailureReason != nil || m.AliCloudMachine.Status.FailureMessage != nil
}

// InstanceIsRunning returns true if the instance is in a running state.
func (m *MachineScope) InstanceIsRunning() bool {
	state := m.GetInstanceState()
	return state != nil && *state == infrav1.InstanceStateRunning
}

// InstanceIsOperational returns true if the instance is in an operational state.
func (m *MachineScope) InstanceIsOperational() bool {
	state := m.GetInstanceState()
	if state == nil {
		return false
	}
	return infrav1.InstanceOperationalStates.Has(string(*state))
}

// InstanceIsInKnownState returns true if the instance is in a known state.
func (m *MachineScope) InstanceIsInKnownState() bool {
	state := m.GetInstanceState()
	if state == nil {
		return false
	}
	return infrav1.InstanceKnownStates.Has(string(*state))
}

// AliCloudMachineIsDeleted returns true if the AliCloudMachine is being deleted.
func (m *MachineScope) AliCloudMachineIsDeleted() bool {
	return !m.AliCloudMachine.DeletionTimestamp.IsZero()
}

// MachineIsDeleted returns true if the CAPI Machine is being deleted.
func (m *MachineScope) MachineIsDeleted() bool {
	return !m.Machine.DeletionTimestamp.IsZero()
}

// GetAliCloudMachine returns the AliCloudMachine object.
func (m *MachineScope) GetAliCloudMachine() *infrav1.AliCloudMachine {
	return m.AliCloudMachine
}

// GetRawBootstrapData returns the bootstrap data from the secret referenced by the Machine.
func (m *MachineScope) GetRawBootstrapData() ([]byte, error) {
	if m.Machine.Spec.Bootstrap.DataSecretName == nil {
		return nil, errors.New("bootstrap data secret is nil")
	}

	secret := &corev1.Secret{}
	key := client.ObjectKey{
		Namespace: m.Namespace(),
		Name:      *m.Machine.Spec.Bootstrap.DataSecretName,
	}
	if err := m.client.Get(context.TODO(), key, secret); err != nil {
		return nil, errors.Wrapf(err, "failed to retrieve bootstrap data secret %s", key)
	}

	value, ok := secret.Data["value"]
	if !ok {
		return nil, errors.New("bootstrap data secret missing 'value' key")
	}

	return value, nil
}
