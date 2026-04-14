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

package scope

import (
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud"
)

// NewAliCloudClients creates SDK clients for the given region.
// Once the AliCloud SDK (darabonba-openapi/v2) is integrated,
// this will create real ECS, VPC, and SLB clients.
func NewAliCloudClients(region string) *cloud.AliCloudClients {
	return &cloud.AliCloudClients{}
}
