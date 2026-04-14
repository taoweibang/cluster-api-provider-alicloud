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
	capiv1beta2 "sigs.k8s.io/cluster-api/api/core/v1beta2"
)

const (
	// ClusterFinalizer allows ReconcileAliCloudCluster to clean up resources before removal.
	ClusterFinalizer = "alicloudcluster.infrastructure.cluster.x-k8s.io"

	// AliCloudClusterControllerIdentityName is the name of the singleton controller identity.
	AliCloudClusterControllerIdentityName = "default"
)

// AliCloudClusterSpec defines the desired state of an AliCloud-based Kubernetes cluster.
type AliCloudClusterSpec struct {
	// NetworkSpec encapsulates all things related to AliCloud network.
	NetworkSpec NetworkSpec `json:"network,omitempty"`

	// Region is the AliCloud region the cluster lives in (e.g. cn-hangzhou, cn-shanghai).
	Region string `json:"region,omitempty"`

	// KeyPairName is the name of the key pair to attach to the bastion host and instances.
	// +optional
	KeyPairName *string `json:"keyPairName,omitempty"`

	// ControlPlaneEndpoint represents the endpoint used to communicate with the control plane.
	// +optional
	ControlPlaneEndpoint clusterv1beta1.APIEndpoint `json:"controlPlaneEndpoint"`

	// AdditionalTags is an optional set of tags to add to AliCloud resources.
	// +optional
	AdditionalTags Tags `json:"additionalTags,omitempty"`

	// ControlPlaneLoadBalancer configures the SLB for the control plane.
	// +optional
	ControlPlaneLoadBalancer *AliCloudSLBSpec `json:"controlPlaneLoadBalancer,omitempty"`

	// SecondaryControlPlaneLoadBalancer is an additional load balancer that can be
	// used for the control plane. An example use case is to have a separate internal
	// load balancer for internal traffic and a separate external load balancer for
	// external traffic.
	// +optional
	SecondaryControlPlaneLoadBalancer *AliCloudSLBSpec `json:"secondaryControlPlaneLoadBalancer,omitempty"`

	// ImageLookupFormat is the image naming format to look up machine images when
	// a machine does not specify an ImageID. When set, this will be used for all
	// cluster machines unless a machine specifies a different ImageLookupFormat.
	// Supports substitutions for {{.BaseOS}} and {{.K8sVersion}}.
	// +optional
	ImageLookupFormat string `json:"imageLookupFormat,omitempty"`

	// ImageLookupRegion is the AliCloud region used to look up machine images.
	// +optional
	ImageLookupRegion string `json:"imageLookupRegion,omitempty"`

	// ImageLookupOwner is the image owner alias used for image lookup (e.g. system, self, others).
	// +optional
	ImageLookupOwner string `json:"imageLookupOwner,omitempty"`

	// ImageLookupOSType is the OS type used for image lookup (e.g. linux, windows).
	// +optional
	ImageLookupOSType string `json:"imageLookupOSType,omitempty"`

	// Bastion contains options to configure the bastion host.
	// +optional
	Bastion Bastion `json:"bastion"`

	// IdentityRef is a reference to an identity to be used when reconciling this cluster.
	// +optional
	IdentityRef *AliCloudIdentityReference `json:"identityRef,omitempty"`

	// OSSBucket configures a supporting OSS bucket for this cluster (e.g. for Ignition bootstrap).
	// +optional
	OSSBucket *OSSBucket `json:"ossBucket,omitempty"`
}

// AliCloudClusterInitializationStatus implements the Cluster API v1beta2 InfraCluster contract
// (status.initialization.provisioned). Without this, core CAPI does not create Machines.
type AliCloudClusterInitializationStatus struct {
	// Provisioned is true when VPC, security groups, NAT, and API server SLB are reconciled.
	// +optional
	Provisioned bool `json:"provisioned,omitempty"`
}

// AliCloudClusterStatus defines the observed state of AliCloudCluster.
type AliCloudClusterStatus struct {
	// +kubebuilder:default=false
	Ready bool `json:"ready"`
	// Initialization carries v1beta2 contract fields read by cluster-api core.
	// +optional
	Initialization AliCloudClusterInitializationStatus `json:"initialization,omitempty"`
	Network        NetworkStatus                       `json:"networkStatus,omitempty"`
	// FailureDomains is a list (CAPI v1beta2 InfraCluster contract). Map-shaped values are rejected by core cluster-controller.
	FailureDomains []capiv1beta2.FailureDomain `json:"failureDomains,omitempty"`
	Bastion        *Instance                   `json:"bastion,omitempty"`
	Conditions     clusterv1beta1.Conditions   `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=alicloudclusters,scope=Namespaced,categories=cluster-api,shortName=acc
// +kubebuilder:storageversion
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Cluster",type="string",JSONPath=".metadata.labels.cluster\\.x-k8s\\.io/cluster-name",description="Cluster to which this AliCloudCluster belongs"
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.ready",description="Cluster infrastructure is ready"
// +kubebuilder:printcolumn:name="VPC",type="string",JSONPath=".spec.network.vpc.id",description="AliCloud VPC the cluster is using"
// +kubebuilder:printcolumn:name="Endpoint",type="string",JSONPath=".spec.controlPlaneEndpoint",description="API Endpoint",priority=1
// +kubebuilder:printcolumn:name="Bastion IP",type="string",JSONPath=".status.bastion.publicIp",description="Bastion IP address"

// AliCloudCluster is the schema for AliCloud ECS based Kubernetes Cluster API.
type AliCloudCluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AliCloudClusterSpec   `json:"spec,omitempty"`
	Status AliCloudClusterStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// AliCloudClusterList contains a list of AliCloudCluster.
type AliCloudClusterList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AliCloudCluster `json:"items"`
}

func (r *AliCloudCluster) GetConditions() clusterv1beta1.Conditions {
	return r.Status.Conditions
}

func (r *AliCloudCluster) SetConditions(conditions clusterv1beta1.Conditions) {
	r.Status.Conditions = conditions
}

// Default sets default values for AliCloudCluster.
func (r *AliCloudCluster) Default() {
	SetDefaultsAliCloudCluster(r)
}

func init() {
	SchemeBuilder.Register(&AliCloudCluster{}, &AliCloudClusterList{})
}
