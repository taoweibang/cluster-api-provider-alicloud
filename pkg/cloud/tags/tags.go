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

package tags

import (
	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

// BuildParams is used to build tags around an existing Tags collection.
type BuildParams struct {
	ClusterName string
	Lifecycle   infrav1.ResourceLifecycle
	Name        *string
	Role        *string
	Additional  infrav1.Tags
}

// Build builds tags from the BuildParams, adding cluster ownership and role tags.
func Build(params BuildParams) infrav1.Tags {
	tags := make(infrav1.Tags)

	tags[infrav1.ClusterKey(params.ClusterName)] = string(params.Lifecycle)
	tags[infrav1.NameAliCloudProviderOwned] = string(params.Lifecycle)

	if params.Role != nil {
		tags[infrav1.NameAliCloudClusterAPIRole] = *params.Role
	}
	if params.Name != nil {
		tags["Name"] = *params.Name
	}

	for k, v := range params.Additional {
		tags[k] = v
	}

	return tags
}

// EnsureTags ensures that desired tags are present on the resource tags.
// It returns the set of tags that need to be added (i.e. missing or different).
func EnsureTags(existing, desired infrav1.Tags) infrav1.Tags {
	return desired.Difference(existing)
}
