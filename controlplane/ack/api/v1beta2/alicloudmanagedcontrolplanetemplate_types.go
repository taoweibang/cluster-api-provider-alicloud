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
)

// AliCloudManagedControlPlaneTemplateResource describes the data needed to create an AliCloudManagedControlPlane from a template.
type AliCloudManagedControlPlaneTemplateResource struct {
	// Standard object's metadata.
	// +optional
	ObjectMeta metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec AliCloudManagedControlPlaneSpec `json:"spec"`
}

// AliCloudManagedControlPlaneTemplateSpec defines the desired state of AliCloudManagedControlPlaneTemplate.
type AliCloudManagedControlPlaneTemplateSpec struct {
	Template AliCloudManagedControlPlaneTemplateResource `json:"template"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=alicloudmanagedcontrolplanetemplates,scope=Namespaced,categories=cluster-api,shortName=acmcpt
// +kubebuilder:storageversion

// AliCloudManagedControlPlaneTemplate is the schema for ACK managed control plane templates.
// It is used with ClusterClass to create AliCloudManagedControlPlane objects.
type AliCloudManagedControlPlaneTemplate struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec AliCloudManagedControlPlaneTemplateSpec `json:"spec,omitempty"`
}

// +kubebuilder:object:root=true

// AliCloudManagedControlPlaneTemplateList contains a list of AliCloudManagedControlPlaneTemplate.
type AliCloudManagedControlPlaneTemplateList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AliCloudManagedControlPlaneTemplate `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AliCloudManagedControlPlaneTemplate{}, &AliCloudManagedControlPlaneTemplateList{})
}
