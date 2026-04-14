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

// AliCloudClusterTemplateSpec defines the desired state of AliCloudClusterTemplate.
type AliCloudClusterTemplateSpec struct {
	Template AliCloudClusterTemplateResource `json:"template"`
}

// AliCloudClusterTemplateResource defines the spec and metadata for AliCloudClusterTemplate.
type AliCloudClusterTemplateResource struct {
	// +optional
	ObjectMeta metav1.ObjectMeta   `json:"metadata,omitempty"`
	Spec       AliCloudClusterSpec `json:"spec"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=alicloudclustertemplates,scope=Namespaced,categories=cluster-api,shortName=acct
// +kubebuilder:storageversion

// AliCloudClusterTemplate is the schema for AliCloud cluster templates.
type AliCloudClusterTemplate struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec AliCloudClusterTemplateSpec `json:"spec,omitempty"`
}

// +kubebuilder:object:root=true

// AliCloudClusterTemplateList contains a list of AliCloudClusterTemplate.
type AliCloudClusterTemplateList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AliCloudClusterTemplate `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AliCloudClusterTemplate{}, &AliCloudClusterTemplateList{})
}
