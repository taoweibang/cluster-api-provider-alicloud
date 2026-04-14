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

// AliCloudManagedClusterSpec defines the desired state of AliCloudManagedCluster.
// This is a thin infrastructure object that mirrors endpoint information from
// the AliCloudManagedControlPlane for Cluster API compatibility.
type AliCloudManagedClusterSpec struct {
	// ControlPlaneEndpoint represents the endpoint used to communicate with the control plane.
	// +optional
	ControlPlaneEndpoint clusterv1beta1.APIEndpoint `json:"controlPlaneEndpoint"`
}

// AliCloudManagedClusterInitializationStatus implements the CAPI v1beta2
// InfrastructureCluster contract.
type AliCloudManagedClusterInitializationStatus struct {
	// Provisioned is true when the managed cluster infrastructure is ready.
	// +optional
	Provisioned bool `json:"provisioned,omitempty"`
}

// AliCloudManagedClusterStatus defines the observed state of AliCloudManagedCluster.
type AliCloudManagedClusterStatus struct {
	// Ready is true when the AliCloudManagedControlPlane has a API server URL.
	// +optional
	Ready bool `json:"ready,omitempty"`

	// Initialization carries v1beta2 contract fields read by cluster-api core.
	// +optional
	Initialization AliCloudManagedClusterInitializationStatus `json:"initialization,omitempty"`

	// FailureDomains specifies a list of available zones that can be used.
	// +optional
	FailureDomains []capiv1beta2.FailureDomain `json:"failureDomains,omitempty"`

	// Conditions defines current service state of the AliCloudManagedCluster.
	// +optional
	Conditions clusterv1beta1.Conditions `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:path=alicloudmanagedclusters,scope=Namespaced,categories=cluster-api,shortName=acmc
// +kubebuilder:storageversion
// +kubebuilder:subresource:status
// +kubebuilder:metadata:labels="cluster.x-k8s.io/v1beta1=v1beta1"
// +kubebuilder:metadata:labels="cluster.x-k8s.io/v1beta2=v1beta2"
// +kubebuilder:printcolumn:name="Cluster",type="string",JSONPath=".metadata.labels.cluster\\.x-k8s\\.io/cluster-name",description="Cluster to which this AliCloudManagedCluster belongs"
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.ready",description="Cluster infrastructure is ready"
// +kubebuilder:printcolumn:name="Endpoint",type="string",JSONPath=".spec.controlPlaneEndpoint.host",description="API Endpoint",priority=1

// AliCloudManagedCluster is a thin infrastructure object used with ACK managed control planes.
// It mirrors endpoint and failure domain information from the AliCloudManagedControlPlane.
type AliCloudManagedCluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AliCloudManagedClusterSpec   `json:"spec,omitempty"`
	Status AliCloudManagedClusterStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// AliCloudManagedClusterList contains a list of AliCloudManagedCluster.
type AliCloudManagedClusterList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AliCloudManagedCluster `json:"items"`
}

// GetConditions returns the conditions for the AliCloudManagedCluster.
func (r *AliCloudManagedCluster) GetConditions() clusterv1beta1.Conditions {
	return r.Status.Conditions
}

// SetConditions sets the conditions for the AliCloudManagedCluster.
func (r *AliCloudManagedCluster) SetConditions(conditions clusterv1beta1.Conditions) {
	r.Status.Conditions = conditions
}

func init() {
	SchemeBuilder.Register(&AliCloudManagedCluster{}, &AliCloudManagedClusterList{})
}
