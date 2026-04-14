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
	"fmt"
	"strings"
)

const (
	// NameAliCloudProviderPrefix is the tag prefix for CAPALI-managed resources.
	NameAliCloudProviderPrefix = "sigs.k8s.io/cluster-api-provider-alicloud/"

	// NameAliCloudProviderOwned is the tag key indicating CAPALI ownership.
	NameAliCloudProviderOwned = NameAliCloudProviderPrefix + "role"

	// NameAliCloudClusterAPIRole is the tag key for the cluster API role.
	NameAliCloudClusterAPIRole = NameAliCloudProviderPrefix + "cluster-api-role"

	// APIServerRoleTagValue is the tag value for API server resources.
	APIServerRoleTagValue = "apiserver"

	// BastionRoleTagValue is the tag value for bastion resources.
	BastionRoleTagValue = "bastion"

	// CommonRoleTagValue is the tag value for common resources.
	CommonRoleTagValue = "common"

	// PublicRoleTagValue is the tag value for public resources.
	PublicRoleTagValue = "public"

	// PrivateRoleTagValue is the tag value for private resources.
	PrivateRoleTagValue = "private"

	// ClusterTagKey is the tag key used to identify cluster resources.
	// Value is "owned" or "shared".
	ClusterTagKey = "kubernetes.io/cluster/%s"

	// ClusterAliCloudCloudProviderTagKey is the tag key used by the AliCloud cloud provider.
	ClusterAliCloudCloudProviderTagKey = "kubernetes.io/cluster/%s"

	// NameKubernetesAliCloudCloudProviderPrefix is the tag prefix for AliCloud cloud provider.
	NameKubernetesAliCloudCloudProviderPrefix = "kubernetes.io/cluster/"

	// TagMaxKeyLength is the maximum length for a tag key in AliCloud.
	TagMaxKeyLength = 128

	// TagMaxValueLength is the maximum length for a tag value in AliCloud.
	TagMaxValueLength = 128

	// TagSystemReservedPrefix is the AliCloud system reserved tag prefix.
	TagSystemReservedPrefix = "acs:"

	// ResourceLifecycleOwned is the value for a resource lifecycle tag indicating CAPALI ownership.
	ResourceLifecycleOwned = "owned"

	// ResourceLifecycleShared is the value for a resource lifecycle tag indicating shared ownership.
	ResourceLifecycleShared = "shared"

	// NameAliCloudVSwitchAssociation is the tag key for VSwitch association type (primary or secondary/CNI).
	NameAliCloudVSwitchAssociation = NameAliCloudProviderPrefix + "association"

	// SecondaryVSwitchTagValue marks a VSwitch as a secondary/CNI VSwitch (e.g. Terway ENI mode).
	SecondaryVSwitchTagValue = "secondary"

	// PrimaryVSwitchTagValue marks a VSwitch as a primary VSwitch.
	PrimaryVSwitchTagValue = "primary"

	// PreventDeletionLabel can be applied to resources to prevent accidental deletion.
	PreventDeletionLabel = "alicloud.cluster.x-k8s.io/prevent-deletion"
)

// Tags defines a map of tags.
type Tags map[string]string

// Equals returns true if the tags are equal.
func (t Tags) Equals(other Tags) bool {
	if len(t) != len(other) {
		return false
	}
	for k, v := range t {
		if other[k] != v {
			return false
		}
	}
	return true
}

// HasOwned returns true if the tags indicate ownership by the given cluster.
func (t Tags) HasOwned(cluster string) bool {
	value, ok := t[ClusterKey(cluster)]
	return ok && ResourceLifecycle(value) == ResourceLifecycleOwned
}

// HasAliCloudCloudProviderOwned returns true if the tags indicate AliCloud cloud provider ownership.
func (t Tags) HasAliCloudCloudProviderOwned(cluster string) bool {
	value, ok := t[fmt.Sprintf(ClusterAliCloudCloudProviderTagKey, cluster)]
	return ok && ResourceLifecycle(value) == ResourceLifecycleOwned
}

// GetRole returns the cluster API role tag value.
func (t Tags) GetRole() string {
	return t[NameAliCloudClusterAPIRole]
}

// Difference returns tags in t that are not in other.
func (t Tags) Difference(other Tags) Tags {
	res := make(Tags)
	for key, value := range t {
		if otherValue, ok := other[key]; !ok || otherValue != value {
			res[key] = value
		}
	}
	return res
}

// Merge merges other into t, overriding existing keys.
func (t Tags) Merge(other Tags) {
	for k, v := range other {
		t[k] = v
	}
}

// ResourceLifecycle configures the lifecycle of a resource.
type ResourceLifecycle string

// ClusterKey returns the tag key for identifying a cluster resource.
func ClusterKey(name string) string {
	return fmt.Sprintf(ClusterTagKey, name)
}

// Validate validates that tag keys and values respect AliCloud limits.
func (t Tags) Validate() error {
	for k, v := range t {
		if len(k) > TagMaxKeyLength {
			return fmt.Errorf("tag key %q exceeds maximum length of %d", k, TagMaxKeyLength)
		}
		if len(v) > TagMaxValueLength {
			return fmt.Errorf("tag value for key %q exceeds maximum length of %d", k, TagMaxValueLength)
		}
		if strings.HasPrefix(k, TagSystemReservedPrefix) {
			return fmt.Errorf("tag key %q uses reserved prefix %q", k, TagSystemReservedPrefix)
		}
	}
	return nil
}
