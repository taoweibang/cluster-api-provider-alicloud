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

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

const (
	// ManagedControlPlaneFinalizer allows the controller to clean up resources on delete.
	ManagedControlPlaneFinalizer = "alicloudmanagedcontrolplane.controlplane.cluster.x-k8s.io"

	// AliCloudManagedControlPlaneKind is the Kind of AliCloudManagedControlPlane.
	AliCloudManagedControlPlaneKind = "AliCloudManagedControlPlane"
)

// ACKClusterType defines the type of ACK cluster.
// +kubebuilder:validation:Enum=ManagedKubernetes;ServerlessKubernetes
type ACKClusterType string

const (
	// ManagedKubernetesClusterType is a standard ACK managed Kubernetes cluster.
	ManagedKubernetesClusterType ACKClusterType = "ManagedKubernetes"

	// ServerlessKubernetesClusterType is an ACK Serverless Kubernetes (ASK) cluster.
	// TODO: ASK support is planned for a future phase.
	ServerlessKubernetesClusterType ACKClusterType = "ServerlessKubernetes"
)

// ACKProxyMode defines the kube-proxy service forwarding mode.
// +kubebuilder:validation:Enum=iptables;ipvs
type ACKProxyMode string

const (
	// IPTablesProxyMode uses iptables for service forwarding.
	IPTablesProxyMode ACKProxyMode = "iptables"
	// IPVSProxyMode uses IPVS for service forwarding (recommended for large clusters).
	IPVSProxyMode ACKProxyMode = "ipvs"
)

// ACKEndpointAccess configures public and private API server endpoint access.
type ACKEndpointAccess struct {
	// Public enables access to the ACK API server from the internet.
	// +optional
	Public *bool `json:"public,omitempty"`

	// Private enables access to the ACK API server from within the VPC.
	// +optional
	Private *bool `json:"private,omitempty"`
}

// ACKLoggingSpec configures which control plane components emit logs.
type ACKLoggingSpec struct {
	// APIServer enables API server logging.
	// +optional
	APIServer bool `json:"apiServer,omitempty"`

	// Audit enables audit logging.
	// +optional
	Audit bool `json:"audit,omitempty"`

	// Scheduler enables scheduler logging.
	// +optional
	Scheduler bool `json:"scheduler,omitempty"`

	// ControllerManager enables controller manager logging.
	// +optional
	ControllerManager bool `json:"controllerManager,omitempty"`
}

// ACKSLSLogging configures Alibaba Cloud SLS (Log Service) integration for the ACK cluster.
type ACKSLSLogging struct {
	// Enabled enables SLS log collection for the cluster.
	// When true, a SLS project is created (or reused) to store control plane and application logs.
	// +optional
	Enabled bool `json:"enabled,omitempty"`

	// ProjectName is the name of the SLS project to use.
	// If empty, ACK creates a project automatically (named k8s-log-<clusterID>).
	// +optional
	ProjectName string `json:"projectName,omitempty"`
}

// ACKAddon describes an ACK component to install or manage.
type ACKAddon struct {
	// Name is the name of the addon (e.g. "coredns", "kube-proxy", "terway-eniip").
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// Version is the version of the addon. If empty, the default version for the
	// cluster's Kubernetes version is used.
	// +optional
	Version string `json:"version,omitempty"`

	// Config is an optional JSON/YAML configuration for the addon.
	// +optional
	Config string `json:"config,omitempty"`
}

// AliCloudManagedControlPlaneSpec defines the desired state of an ACK cluster.
type AliCloudManagedControlPlaneSpec struct {
	// ACKClusterID allows you to specify the ID of an existing ACK cluster.
	// If not specified, a new cluster will be created based on the namespace and name.
	// +optional
	ACKClusterID string `json:"ackClusterID,omitempty"`

	// IdentityRef is a reference to an AliCloud identity to use when reconciling this control plane.
	// If no identity is specified, the default controller identity will be used.
	// +optional
	IdentityRef *infrav1.AliCloudIdentityReference `json:"identityRef,omitempty"`

	// NetworkSpec encapsulates all things related to AliCloud network.
	// +optional
	NetworkSpec infrav1.NetworkSpec `json:"network,omitempty"`

	// Region is the AliCloud region the cluster lives in (e.g. cn-hangzhou, cn-shanghai).
	// +kubebuilder:validation:MinLength=1
	Region string `json:"region"`

	// Version defines the desired Kubernetes version for the ACK cluster.
	// Must be a version supported by ACK (e.g. "1.28.9-aliyun.1").
	// +kubebuilder:validation:MinLength=2
	// +kubebuilder:validation:Pattern=`^[0-9]+\.[0-9]+(\.[0-9]+)?(-[a-zA-Z0-9.]+)?$`
	// +optional
	Version *string `json:"version,omitempty"`

	// ClusterType defines the type of ACK cluster to create.
	// Defaults to ManagedKubernetes.
	// +kubebuilder:default=ManagedKubernetes
	// +optional
	ClusterType ACKClusterType `json:"clusterType,omitempty"`

	// PodCIDR is the CIDR block for pod IP addresses.
	// Defaults to 172.20.0.0/16 if not specified.
	// +optional
	PodCIDR string `json:"podCIDR,omitempty"`

	// ServiceCIDR is the CIDR block for service IP addresses.
	// Defaults to 172.21.0.0/20 if not specified.
	// +optional
	ServiceCIDR string `json:"serviceCIDR,omitempty"`

	// EndpointAccess configures public and private API server endpoint access.
	// +optional
	EndpointAccess ACKEndpointAccess `json:"endpointAccess,omitempty"`

	// Logging configures control plane component logging.
	// +optional
	Logging *ACKLoggingSpec `json:"logging,omitempty"`

	// Addons defines ACK cluster addons to manage (e.g. coredns, kube-proxy, terway-eniip).
	// +optional
	Addons []ACKAddon `json:"addons,omitempty"`

	// AssociateOIDCProvider enables RRSA (RAM Roles for Service Accounts) / OIDC for the cluster.
	// When enabled, an OIDC provider is created to allow pod-level RAM roles.
	// +optional
	AssociateOIDCProvider bool `json:"associateOIDCProvider,omitempty"`

	// AdditionalTags is an optional set of tags to add to AliCloud resources managed by this control plane.
	// +optional
	AdditionalTags infrav1.Tags `json:"additionalTags,omitempty"`

	// PodVSwitchIDs is the list of VSwitch IDs dedicated to Pod ENIs when using Terway CNI.
	// Required when the addons list includes "terway-eniip" or "terway-eni".
	// These VSwitches must be in the same VPC but can be in different availability zones.
	// +optional
	PodVSwitchIDs []string `json:"podVSwitchIDs,omitempty"`

	// ProxyMode sets the kube-proxy service forwarding mode for the ACK cluster.
	// Valid values are "iptables" (default) and "ipvs".
	// IPVS is recommended for clusters with many services (>1000) for better performance.
	// +kubebuilder:default=ipvs
	// +optional
	ProxyMode ACKProxyMode `json:"proxyMode,omitempty"`

	// Tags is a list of key-value tags to attach to the ACK cluster resource.
	// These tags appear in the ACK console and can be used for cost allocation and resource management.
	// +optional
	Tags []ACKTag `json:"tags,omitempty"`

	// Timezone sets the timezone for the ACK cluster nodes (e.g. "Asia/Shanghai").
	// If empty, the region default is used.
	// +optional
	Timezone string `json:"timezone,omitempty"`

	// DeletionProtection enables cluster deletion protection.
	// When true, the cluster cannot be deleted from the ACK console or via API
	// until protection is explicitly disabled. Recommended for production clusters.
	// Defaults to false.
	// +optional
	DeletionProtection bool `json:"deletionProtection,omitempty"`

	// SLSLogging configures Alibaba Cloud Log Service (SLS) integration for the cluster.
	// When enabled, cluster control plane and application logs are collected into an SLS project.
	// +optional
	SLSLogging *ACKSLSLogging `json:"slsLogging,omitempty"`

	// ControlPlaneEndpoint represents the endpoint used to communicate with the control plane.
	// This is set by the controller after the ACK cluster is created.
	// +optional
	ControlPlaneEndpoint clusterv1beta1.APIEndpoint `json:"controlPlaneEndpoint"`
}

// ACKTag is a key-value tag for ACK cluster resources.
type ACKTag struct {
	// Key is the tag key.
	// +kubebuilder:validation:MinLength=1
	Key string `json:"key"`
	// Value is the tag value.
	// +optional
	Value string `json:"value,omitempty"`
}

// AliCloudManagedControlPlaneInitializationStatus holds fields required by
// the Cluster API v1beta2 ControlPlane contract.
type AliCloudManagedControlPlaneInitializationStatus struct {
	// controlPlaneInitialized is true when the ACK cluster API server is reachable.
	// This satisfies the CAPI v1beta2 ControlPlane contract.
	// +optional
	ControlPlaneInitialized *bool `json:"controlPlaneInitialized,omitempty"`
}

// AliCloudManagedControlPlaneStatus defines the observed state of AliCloudManagedControlPlane.
type AliCloudManagedControlPlaneStatus struct {
	// Ready indicates that the ACK control plane is ready.
	// +optional
	Ready bool `json:"ready,omitempty"`

	// Initialization holds initialization status fields required by the
	// CAPI v1beta2 ControlPlane contract.
	// +optional
	Initialization *AliCloudManagedControlPlaneInitializationStatus `json:"initialization,omitempty"`

	// Initialized is true when the ACK cluster has been created and is reachable.
	// Deprecated: use Initialization.ControlPlaneInitialized instead.
	// +optional
	Initialized bool `json:"initialized,omitempty"`

	// ExternalManagedControlPlane indicates the control plane is external (ACK manages it).
	// This is always true for ACK clusters.
	// +optional
	ExternalManagedControlPlane *bool `json:"externalManagedControlPlane,omitempty"`

	// ACKClusterID is the ID of the provisioned ACK cluster.
	// +optional
	ACKClusterID string `json:"ackClusterID,omitempty"`

	// OIDCProviderARN is the ARN of the OIDC provider if AssociateOIDCProvider was set.
	// +optional
	OIDCProviderARN string `json:"oidcProviderARN,omitempty"`

	// NetworkStatus contains the network-level status information.
	// +optional
	Network infrav1.NetworkStatus `json:"networkStatus,omitempty"`

	// FailureDomains specifies the zones in which the cluster nodes reside.
	// +optional
	FailureDomains []capiv1beta2.FailureDomain `json:"failureDomains,omitempty"`

	// Conditions defines current state of the AliCloudManagedControlPlane.
	// +optional
	Conditions clusterv1beta1.Conditions `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=alicloudmanagedcontrolplanes,scope=Namespaced,categories=cluster-api,shortName=acmcp
// +kubebuilder:storageversion
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cluster.x-k8s.io/v1beta1=v1beta1"
// +kubebuilder:metadata:labels="cluster.x-k8s.io/v1beta2=v1beta2"
// +kubebuilder:printcolumn:name="Cluster",type="string",JSONPath=".metadata.labels.cluster\\.x-k8s\\.io/cluster-name",description="Cluster to which this AliCloudManagedControlPlane belongs"
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.ready",description="Control plane is ready"
// +kubebuilder:printcolumn:name="ClusterID",type="string",JSONPath=".status.ackClusterID",description="ACK Cluster ID"
// +kubebuilder:printcolumn:name="Endpoint",type="string",JSONPath=".spec.controlPlaneEndpoint.host",description="ACK API Endpoint",priority=1
// +kubebuilder:printcolumn:name="Version",type="string",JSONPath=".spec.version",description="Kubernetes version"

// AliCloudManagedControlPlane is the schema for ACK managed Kubernetes control planes.
// It represents an ACK cluster managed by Cluster API.
type AliCloudManagedControlPlane struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AliCloudManagedControlPlaneSpec   `json:"spec,omitempty"`
	Status AliCloudManagedControlPlaneStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// AliCloudManagedControlPlaneList contains a list of AliCloudManagedControlPlane.
type AliCloudManagedControlPlaneList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AliCloudManagedControlPlane `json:"items"`
}

// GetConditions returns the conditions for the AliCloudManagedControlPlane.
func (r *AliCloudManagedControlPlane) GetConditions() clusterv1beta1.Conditions {
	return r.Status.Conditions
}

// SetConditions sets the conditions for the AliCloudManagedControlPlane.
func (r *AliCloudManagedControlPlane) SetConditions(conditions clusterv1beta1.Conditions) {
	r.Status.Conditions = conditions
}

// Default sets default values for AliCloudManagedControlPlane.
func (r *AliCloudManagedControlPlane) Default() {
	if r.Spec.ClusterType == "" {
		r.Spec.ClusterType = ManagedKubernetesClusterType
	}
	if r.Spec.EndpointAccess.Public == nil {
		t := true
		r.Spec.EndpointAccess.Public = &t
	}
	if r.Spec.EndpointAccess.Private == nil {
		t := true
		r.Spec.EndpointAccess.Private = &t
	}
}

func init() {
	SchemeBuilder.Register(&AliCloudManagedControlPlane{}, &AliCloudManagedControlPlaneList{})
}
