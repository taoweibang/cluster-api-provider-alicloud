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
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

// NodePoolImageType defines the image type for ACK node pool nodes.
// +kubebuilder:validation:Enum=AliyunLinux;AliyunLinux3;AliyunLinux3Pro;AliyunLinux3ContainerOptimized;AliyunLinux4ContainerOptimized;CentOS;Windows;WindowsCore;ContainerOS;ContainerOSGPU;Ubuntu
type NodePoolImageType string

const (
	// AliyunLinux2ImageType is Alibaba Cloud Linux 2 (legacy, use AliyunLinux3 or newer).
	AliyunLinux2ImageType NodePoolImageType = "AliyunLinux"
	// AliyunLinux3ImageType is Alibaba Cloud Linux 3.2104 LTS 64-bit.
	AliyunLinux3ImageType NodePoolImageType = "AliyunLinux3"
	// AliyunLinux3ProImageType is Alibaba Cloud Linux 3 Pro 64-bit.
	AliyunLinux3ProImageType NodePoolImageType = "AliyunLinux3Pro"
	// AliyunLinux3ContainerOptimizedImageType is Alibaba Cloud Linux 3.2104 LTS 64-bit Container Optimized Edition.
	AliyunLinux3ContainerOptimizedImageType NodePoolImageType = "AliyunLinux3ContainerOptimized"
	// AliyunLinux4ContainerOptimizedImageType is Alibaba Cloud Linux 4 LTS 64-bit Container Optimized Edition.
	AliyunLinux4ContainerOptimizedImageType NodePoolImageType = "AliyunLinux4ContainerOptimized"
	// CentOSImageType is CentOS (legacy).
	CentOSImageType NodePoolImageType = "CentOS"
	// WindowsImageType is Windows Server.
	WindowsImageType NodePoolImageType = "Windows"
	// WindowsCoreImageType is Windows Server Core.
	WindowsCoreImageType NodePoolImageType = "WindowsCore"
	// ContainerOSImageType is ContainerOS.
	ContainerOSImageType NodePoolImageType = "ContainerOS"
	// ContainerOSGPUImageType is ContainerOS GPU edition.
	ContainerOSGPUImageType NodePoolImageType = "ContainerOSGPU"
	// UbuntuImageType is Ubuntu 24.04.
	UbuntuImageType NodePoolImageType = "Ubuntu"
)

// NodePoolInstanceChargeType defines the charge type for ACK node pool instances.
// +kubebuilder:validation:Enum=PostPaid;PrePaid;Spot
type NodePoolInstanceChargeType string

const (
	// PostPaidChargeType is pay-as-you-go.
	PostPaidChargeType NodePoolInstanceChargeType = "PostPaid"
	// PrePaidChargeType is subscription.
	PrePaidChargeType NodePoolInstanceChargeType = "PrePaid"
	// SpotChargeType is preemptible instances.
	SpotChargeType NodePoolInstanceChargeType = "Spot"
)

// ManagedMachinePoolScaling defines the min/max/desired for node pool scaling.
type ManagedMachinePoolScaling struct {
	// MinSize is the minimum number of nodes in the node pool.
	// +optional
	// +kubebuilder:validation:Minimum=0
	MinSize *int32 `json:"minSize,omitempty"`

	// MaxSize is the maximum number of nodes in the node pool.
	// +optional
	// +kubebuilder:validation:Minimum=0
	MaxSize *int32 `json:"maxSize,omitempty"`
}

// AliCloudManagedMachinePoolSpec defines the desired state of AliCloudManagedMachinePool.
type AliCloudManagedMachinePoolSpec struct {
	// NodePoolName is the name of the ACK node pool.
	// If not specified, a name will be generated from the cluster and machine pool names.
	// +optional
	NodePoolName string `json:"nodePoolName,omitempty"`

	// KeyPairName is the name of the ECS key pair to attach to node pool instances.
	// When set, the key pair enables SSH access to the worker nodes.
	// The key pair must already exist in the AliCloud region.
	// +optional
	KeyPairName *string `json:"keyPairName,omitempty"`

	// VSwitchIDs is the list of VSwitch IDs to use for the node pool.
	// Nodes are distributed across these VSwitches.
	// +optional
	VSwitchIDs []string `json:"vswitchIDs,omitempty"`

	// InstanceTypes is the list of ECS instance types for the node pool.
	// ACK will use these types for capacity allocation.
	// +kubebuilder:validation:MinItems=1
	InstanceTypes []string `json:"instanceTypes"`

	// ImageType is the OS image type for node pool instances.
	// +kubebuilder:default=AliyunLinux4ContainerOptimized
	// +optional
	ImageType NodePoolImageType `json:"imageType,omitempty"`

	// InstanceChargeType is the billing method for node pool instances.
	// +kubebuilder:default=PostPaid
	// +optional
	InstanceChargeType NodePoolInstanceChargeType `json:"instanceChargeType,omitempty"`

	// Scaling configures autoscaling for the node pool.
	// +optional
	Scaling *ManagedMachinePoolScaling `json:"scaling,omitempty"`

	// Labels are the Kubernetes labels to apply to nodes in this pool.
	// +optional
	Labels map[string]string `json:"labels,omitempty"`

	// Taints are the Kubernetes taints to apply to nodes in this pool.
	// +optional
	Taints []corev1.Taint `json:"taints,omitempty"`

	// AdditionalTags is an optional set of AliCloud tags to add to the node pool resources.
	// +optional
	AdditionalTags infrav1.Tags `json:"additionalTags,omitempty"`

	// ProviderIDList is the list of provider IDs for the nodes in this pool.
	// This field is set by the controller.
	// +optional
	ProviderIDList []string `json:"providerIDList,omitempty"`
}

// AliCloudManagedMachinePoolStatus defines the observed state of AliCloudManagedMachinePool.
type AliCloudManagedMachinePoolStatus struct {
	// Ready indicates that the node pool is ready.
	// +optional
	Ready bool `json:"ready,omitempty"`

	// NodePoolID is the ID of the ACK node pool.
	// +optional
	NodePoolID string `json:"nodePoolID,omitempty"`

	// Replicas is the number of nodes currently provisioned in the node pool.
	// +optional
	Replicas int32 `json:"replicas,omitempty"`

	// Conditions defines current state of the AliCloudManagedMachinePool.
	// +optional
	Conditions clusterv1beta1.Conditions `json:"conditions,omitempty"`

	// FailureReason indicates the reason for failure, if any.
	// +optional
	FailureReason *string `json:"failureReason,omitempty"`

	// FailureMessage indicates a message describing the failure.
	// +optional
	FailureMessage *string `json:"failureMessage,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=alicloudmanagedmachinepools,scope=Namespaced,categories=cluster-api,shortName=acmmp
// +kubebuilder:storageversion
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cluster.x-k8s.io/v1beta1=v1beta1"
// +kubebuilder:metadata:labels="cluster.x-k8s.io/v1beta2=v1beta2"
// +kubebuilder:printcolumn:name="Cluster",type="string",JSONPath=".metadata.labels.cluster\\.x-k8s\\.io/cluster-name",description="Cluster to which this pool belongs"
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.ready",description="Node pool is ready"
// +kubebuilder:printcolumn:name="NodePoolID",type="string",JSONPath=".status.nodePoolID",description="ACK Node Pool ID"
// +kubebuilder:printcolumn:name="Replicas",type="integer",JSONPath=".status.replicas",description="Number of nodes"

// AliCloudManagedMachinePool is the schema for ACK managed node pools.
// It maps to an ACK node pool and manages ECS instances that join an ACK cluster as worker nodes.
type AliCloudManagedMachinePool struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AliCloudManagedMachinePoolSpec   `json:"spec,omitempty"`
	Status AliCloudManagedMachinePoolStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// AliCloudManagedMachinePoolList contains a list of AliCloudManagedMachinePool.
type AliCloudManagedMachinePoolList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AliCloudManagedMachinePool `json:"items"`
}

// GetConditions returns the conditions for the AliCloudManagedMachinePool.
func (r *AliCloudManagedMachinePool) GetConditions() clusterv1beta1.Conditions {
	return r.Status.Conditions
}

// SetConditions sets the conditions for the AliCloudManagedMachinePool.
func (r *AliCloudManagedMachinePool) SetConditions(conditions clusterv1beta1.Conditions) {
	r.Status.Conditions = conditions
}

func init() {
	SchemeBuilder.Register(&AliCloudManagedMachinePool{}, &AliCloudManagedMachinePoolList{})
}
