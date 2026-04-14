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

package v1beta2

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
)

const (
	// MachineFinalizer allows ReconcileAliCloudMachine to clean up resources before removal.
	MachineFinalizer = "alicloudmachine.infrastructure.cluster.x-k8s.io"
)

// AliCloudMachineSpec defines the desired state of an AliCloud ECS instance.
type AliCloudMachineSpec struct {
	// ProviderID is the unique identifier as specified by the cloud provider.
	ProviderID *string `json:"providerID,omitempty"`

	// InstanceID is the ECS instance ID for this machine.
	InstanceID *string `json:"instanceID,omitempty"`

	// ImageID is the AliCloud image ID to use for this instance.
	// +optional
	ImageID *string `json:"imageID,omitempty"`

	// ImageLookupFormat is the image naming format to look up the image for this
	// machine. It will be ignored if an explicit ImageID is set. Supports
	// substitutions for {{.BaseOS}} and {{.K8sVersion}}.
	// +optional
	ImageLookupFormat string `json:"imageLookupFormat,omitempty"`

	// ImageLookupOSType is the name of the base operating system to use for
	// image lookup when ImageID is not set.
	// +optional
	ImageLookupOSType string `json:"imageLookupOSType,omitempty"`

	// ImageLookupOwner is the image owner alias for image lookup (e.g. system, self, others).
	// +optional
	ImageLookupOwner string `json:"imageLookupOwner,omitempty"`

	// InstanceType is the ECS instance type (e.g. ecs.g7.xlarge).
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength:=2
	InstanceType string `json:"instanceType"`

	// AdditionalTags is an optional set of tags to add to an instance.
	// +optional
	AdditionalTags Tags `json:"additionalTags,omitempty"`

	// RAMRoleName is the name of the RAM instance role to assign to the instance.
	// +optional
	RAMRoleName string `json:"ramRoleName,omitempty"`

	// InternetAccessible configures public internet access for the instance.
	// +optional
	InternetAccessible *InternetAccessible `json:"internetAccessible,omitempty"`

	// SecurityGroupIDs are the security groups to associate with the instance.
	// +optional
	SecurityGroupIDs []string `json:"securityGroupIDs,omitempty"`

	// AdditionalSecurityGroups is an array of references to security groups that should be applied to the instance.
	// +optional
	AdditionalSecurityGroups []AliCloudResourceReference `json:"additionalSecurityGroups,omitempty"`

	// VSwitchID is the VSwitch to place this instance in.
	// +optional
	VSwitchID *string `json:"vswitchID,omitempty"`

	// KeyPairName is the name of the SSH key pair to attach.
	// +optional
	KeyPairName *string `json:"keyPairName,omitempty"`

	// SystemDisk configures the system disk.
	// +optional
	SystemDisk *Disk `json:"systemDisk,omitempty"`

	// DataDisks configures additional data disks.
	// +optional
	DataDisks []Disk `json:"dataDisks,omitempty"`

	// SpotStrategy is the spot instance strategy (NoSpot, SpotWithPriceLimit, SpotAsPriceGo).
	// +kubebuilder:validation:Enum=NoSpot;SpotWithPriceLimit;SpotAsPriceGo
	// +optional
	SpotStrategy *string `json:"spotStrategy,omitempty"`

	// SpotPriceLimit is the maximum price per hour for spot instances (decimal string, e.g. "0.05").
	// Serialized as string because OpenAPI/CRD does not reliably support float across tooling.
	// +optional
	SpotPriceLimit *string `json:"spotPriceLimit,omitempty"`

	// PublicIP specifies whether the instance should get a public IP.
	// Precedence: 1. This field if set, 2. Cluster setting, 3. VSwitch default.
	// +optional
	PublicIP *bool `json:"publicIP,omitempty"`

	// NetworkInterfaces is a list of ENIs to associate with the instance.
	// +optional
	// +kubebuilder:validation:MaxItems=2
	NetworkInterfaces []string `json:"networkInterfaces,omitempty"`

	// UncompressedUserData mirrors CAPA/AWSMachine: when false, bootstrap data is gzip-compressed before
	// Base64 encoding (recommended for large kubeadm cloud-config). When true, raw data is sent (must stay
	// within Alibaba ECS 32 KiB pre-Base64 limit). When nil, gzip is applied only if the payload exceeds that limit.
	// +optional
	UncompressedUserData *bool `json:"uncompressedUserData,omitempty"`

	// CloudInit defines options related to cloud-init bootstrapping.
	// +optional
	CloudInit CloudInit `json:"cloudInit,omitempty"`

	// SecurityGroupOverrides is an optional set of security groups to use for the node.
	// +optional
	SecurityGroupOverrides map[SecurityGroupRole]string `json:"securityGroupOverrides,omitempty"`

	// DeploymentSetID specifies the deployment set to place this instance in.
	// Deployment sets ensure instances are distributed across different physical servers
	// for high availability (similar to AWS Placement Groups).
	// +optional
	DeploymentSetID string `json:"deploymentSetId,omitempty"`
}

// InternetAccessible defines internet access configuration for an ECS instance.
type InternetAccessible struct {
	// InternetMaxBandwidthOut is the maximum outbound public bandwidth (Mbit/s).
	// +optional
	InternetMaxBandwidthOut *int64 `json:"internetMaxBandwidthOut,omitempty"`

	// InternetChargeType is the billing method for network usage (PayByTraffic, PayByBandwidth).
	// +kubebuilder:validation:Enum=PayByTraffic;PayByBandwidth
	// +optional
	InternetChargeType *string `json:"internetChargeType,omitempty"`
}

// CloudInit defines options related to cloud-init bootstrapping.
type CloudInit struct {
	// InsecureSkipSecretsManager, when set to true will not use a secret backend for userdata.
	InsecureSkipSecretsManager bool `json:"insecureSkipSecretsManager,omitempty"`
}

// AliCloudMachineInitializationStatus implements the Cluster API v1beta2 InfraMachine contract
// (status.initialization.provisioned).
type AliCloudMachineInitializationStatus struct {
	// Provisioned is true when the ECS instance exists and is ready for bootstrap.
	// +optional
	Provisioned bool `json:"provisioned,omitempty"`
}

// AliCloudMachineStatus defines the observed state of AliCloudMachine.
type AliCloudMachineStatus struct {
	// Ready is true when the provider resource is ready.
	// +optional
	Ready bool `json:"ready"`
	// Initialization carries v1beta2 contract fields read by cluster-api core.
	// +optional
	Initialization AliCloudMachineInitializationStatus `json:"initialization,omitempty"`

	// Interruptible reports that this machine is using spot instances.
	// +optional
	Interruptible bool `json:"interruptible,omitempty"`

	// Addresses contains the instance associated addresses.
	Addresses []clusterv1beta1.MachineAddress `json:"addresses,omitempty"`

	// InstanceState is the state of the ECS instance.
	// +optional
	InstanceState *InstanceState `json:"instanceState,omitempty"`

	// FailureReason will be set when there is a terminal problem reconciling.
	// +optional
	FailureReason *string `json:"failureReason,omitempty"`

	// FailureMessage will be set when there is a terminal problem reconciling.
	// +optional
	FailureMessage *string `json:"failureMessage,omitempty"`

	// Conditions defines current service state of the AliCloudMachine.
	// +optional
	Conditions clusterv1beta1.Conditions `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=alicloudmachines,scope=Namespaced,categories=cluster-api,shortName=acm
// +kubebuilder:storageversion
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Cluster",type="string",JSONPath=".metadata.labels.cluster\\.x-k8s\\.io/cluster-name",description="Cluster to which this AliCloudMachine belongs"
// +kubebuilder:printcolumn:name="State",type="string",JSONPath=".status.instanceState",description="ECS instance state"
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.ready",description="Machine ready status"
// +kubebuilder:printcolumn:name="InstanceID",type="string",JSONPath=".spec.providerID",description="ECS instance ID"
// +kubebuilder:printcolumn:name="Machine",type="string",JSONPath=".metadata.ownerReferences[?(@.kind==\"Machine\")].name",description="Machine object which owns this AliCloudMachine"

// AliCloudMachine is the schema for AliCloud ECS machines.
type AliCloudMachine struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AliCloudMachineSpec   `json:"spec,omitempty"`
	Status AliCloudMachineStatus `json:"status,omitempty"`
}

func (r *AliCloudMachine) GetConditions() clusterv1beta1.Conditions {
	return r.Status.Conditions
}

func (r *AliCloudMachine) SetConditions(conditions clusterv1beta1.Conditions) {
	r.Status.Conditions = conditions
}

// +kubebuilder:object:root=true

// AliCloudMachineList contains a list of AliCloudMachine.
type AliCloudMachineList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AliCloudMachine `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AliCloudMachine{}, &AliCloudMachineList{})
}
