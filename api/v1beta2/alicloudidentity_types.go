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

// AliCloudIdentityKind defines allowed AliCloud identity types.
type AliCloudIdentityKind string

var (
	// ControllerIdentityKind defines identity reference kind as AliCloudClusterControllerIdentity.
	ControllerIdentityKind = AliCloudIdentityKind("AliCloudClusterControllerIdentity")

	// ClusterRoleIdentityKind defines identity reference kind as AliCloudClusterRoleIdentity.
	ClusterRoleIdentityKind = AliCloudIdentityKind("AliCloudClusterRoleIdentity")

	// ClusterStaticIdentityKind defines identity reference kind as AliCloudClusterStaticIdentity.
	ClusterStaticIdentityKind = AliCloudIdentityKind("AliCloudClusterStaticIdentity")
)

// AliCloudIdentityReference specifies an identity reference.
type AliCloudIdentityReference struct {
	// Name of the identity.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// Kind of the identity.
	// +kubebuilder:validation:Enum=AliCloudClusterControllerIdentity;AliCloudClusterRoleIdentity;AliCloudClusterStaticIdentity
	Kind AliCloudIdentityKind `json:"kind"`
}

// AliCloudClusterIdentitySpec defines common fields for all identity types.
type AliCloudClusterIdentitySpec struct {
	// AllowedNamespaces limits namespaces that can use this identity.
	// +optional
	AllowedNamespaces *AllowedNamespaces `json:"allowedNamespaces,omitempty"`
}

// AllowedNamespaces defines which namespaces are allowed to use an identity.
type AllowedNamespaces struct {
	// NamespaceList is a list of namespaces.
	// +optional
	NamespaceList []string `json:"list,omitempty"`

	// Selector is a label selector for namespaces.
	// +optional
	Selector metav1.LabelSelector `json:"selector,omitempty"`
}

// AliCloudClusterControllerIdentitySpec defines the singleton controller identity.
type AliCloudClusterControllerIdentitySpec struct {
	AliCloudClusterIdentitySpec `json:",inline"`

	// ECSMetadataRoleName is the RAM role name to use from the ECS instance metadata service
	// when the controller pod has no static credentials in the environment (e.g. after
	// `clusteralicloudadm controller zero-credentials`). If empty, the metadata service
	// auto-discovers the RAM role attached to the ECS instance hosting the node.
	// +optional
	ECSMetadataRoleName string `json:"ecsMetadataRoleName,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=alicloudclustercontrolleridentities,scope=Cluster,categories=cluster-api,shortName=accid
// +kubebuilder:storageversion

// AliCloudClusterControllerIdentity is a cluster-scoped identity using the controller's own credentials.
type AliCloudClusterControllerIdentity struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	// Spec for this AliCloudClusterControllerIdentity.
	Spec AliCloudClusterControllerIdentitySpec `json:"spec,omitempty"`
}

// +kubebuilder:object:root=true

// AliCloudClusterControllerIdentityList contains a list of AliCloudClusterControllerIdentity.
type AliCloudClusterControllerIdentityList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AliCloudClusterControllerIdentity `json:"items"`
}

// AliCloudClusterStaticIdentitySpec defines static credentials via a Secret reference.
type AliCloudClusterStaticIdentitySpec struct {
	AliCloudClusterIdentitySpec `json:",inline"`

	// SecretRef references a Secret containing accessKeyID and accessKeySecret.
	SecretRef string `json:"secretRef"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=alicloudclusterstaticidentities,scope=Cluster,categories=cluster-api,shortName=acsid
// +kubebuilder:storageversion

// AliCloudClusterStaticIdentity represents static AliCloud credentials.
type AliCloudClusterStaticIdentity struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec AliCloudClusterStaticIdentitySpec `json:"spec,omitempty"`
}

// +kubebuilder:object:root=true

// AliCloudClusterStaticIdentityList contains a list of AliCloudClusterStaticIdentity.
type AliCloudClusterStaticIdentityList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AliCloudClusterStaticIdentity `json:"items"`
}

// AliCloudClusterRoleIdentitySpec defines an identity using STS AssumeRole.
type AliCloudClusterRoleIdentitySpec struct {
	AliCloudClusterIdentitySpec `json:",inline"`

	// RoleARN is the ARN of the RAM role to assume.
	RoleARN string `json:"roleARN"`

	// SourceIdentityRef is a reference to another identity used to assume the role.
	// +optional
	SourceIdentityRef *AliCloudIdentityReference `json:"sourceIdentityRef,omitempty"`

	// SessionName is the STS session name.
	// +optional
	SessionName string `json:"sessionName,omitempty"`

	// DurationSeconds is the STS token duration.
	// +optional
	DurationSeconds int32 `json:"durationSeconds,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=alicloudclusterroleidentities,scope=Cluster,categories=cluster-api,shortName=acrid
// +kubebuilder:storageversion

// AliCloudClusterRoleIdentity represents an STS AssumeRole identity.
type AliCloudClusterRoleIdentity struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AliCloudClusterRoleIdentitySpec   `json:"spec,omitempty"`
	Status AliCloudClusterRoleIdentityStatus `json:"status,omitempty"`
}

// AliCloudClusterRoleIdentityStatus defines the observed state.
type AliCloudClusterRoleIdentityStatus struct {
	// Conditions defines the current state.
	// +optional
	Conditions clusterv1beta1.Conditions `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true

// AliCloudClusterRoleIdentityList contains a list of AliCloudClusterRoleIdentity.
type AliCloudClusterRoleIdentityList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AliCloudClusterRoleIdentity `json:"items"`
}

func init() {
	SchemeBuilder.Register(
		&AliCloudClusterControllerIdentity{}, &AliCloudClusterControllerIdentityList{},
		&AliCloudClusterStaticIdentity{}, &AliCloudClusterStaticIdentityList{},
		&AliCloudClusterRoleIdentity{}, &AliCloudClusterRoleIdentityList{},
	)
}
