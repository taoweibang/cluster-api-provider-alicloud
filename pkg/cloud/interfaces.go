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

package cloud

import (
	"sigs.k8s.io/controller-runtime/pkg/client"

	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/logger"
)

// Session represents an AliCloud session holding SDK clients config.
type Session interface {
	AliCloudClients() *AliCloudClients
}

// AliCloudClients holds the AliCloud SDK client stubs.
// These will be populated with real SDK clients once the SDK is integrated.
type AliCloudClients struct{}

// ScopeUsage is used to indicate which controller is using a scope.
type ScopeUsage interface {
	ControllerName() string
}

// ClusterObject represents an AliCloud cluster object.
type ClusterObject interface {
	v1beta1conditions.Setter
}

// ClusterScoper is the interface for a cluster scope.
type ClusterScoper interface {
	logger.Wrapper
	Session
	ScopeUsage

	Name() string
	Namespace() string
	InfraClusterName() string
	Region() string
	KubernetesClusterName() string
	InfraCluster() ClusterObject
	ClusterObj() *clusterv1.Cluster
	IdentityRef() *infrav1.AliCloudIdentityReference
	ListOptionsLabelSelector() client.ListOption
	APIServerPort() int32
	AdditionalTags() infrav1.Tags
	SetFailureDomain(id string, spec clusterv1.FailureDomain)
	PatchObject() error
	Close() error
}

// SessionMetadata provides information for managing AliCloud sessions for a resource.
type SessionMetadata interface {
	Namespace() string
	InfraClusterName() string
	InfraCluster() ClusterObject
	IdentityRef() *infrav1.AliCloudIdentityReference
	ControllerName() string
}
