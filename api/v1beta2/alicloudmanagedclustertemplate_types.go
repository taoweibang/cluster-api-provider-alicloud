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

// AliCloudManagedClusterTemplateResource describes the data needed to create an AliCloudManagedCluster from a template.
type AliCloudManagedClusterTemplateResource struct {
	// Standard object's metadata.
	// +optional
	ObjectMeta metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec AliCloudManagedClusterSpec `json:"spec"`
}

// AliCloudManagedClusterTemplateSpec defines the desired state of AliCloudManagedClusterTemplate.
type AliCloudManagedClusterTemplateSpec struct {
	Template AliCloudManagedClusterTemplateResource `json:"template"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=alicloudmanagedclustertemplates,scope=Namespaced,categories=cluster-api,shortName=acmct
// +kubebuilder:storageversion

// AliCloudManagedClusterTemplate is the schema for AliCloud managed cluster templates.
// It is used with ClusterClass to create AliCloudManagedCluster objects.
type AliCloudManagedClusterTemplate struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec AliCloudManagedClusterTemplateSpec `json:"spec,omitempty"`
}

// +kubebuilder:object:root=true

// AliCloudManagedClusterTemplateList contains a list of AliCloudManagedClusterTemplate.
type AliCloudManagedClusterTemplateList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AliCloudManagedClusterTemplate `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AliCloudManagedClusterTemplate{}, &AliCloudManagedClusterTemplateList{})
}
