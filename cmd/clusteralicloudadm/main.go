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

// clusteralicloudadm is the management utility for Cluster API Provider AliCloud.
// Analogous to clusterawsadm in CAPA: manages bootstrap prerequisites such as
// RAM roles required by workload cluster nodes.
package main

import (
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/cmd/clusteralicloudadm/cmd"
)

func main() {
	cmd.Execute()
}
