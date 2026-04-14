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

// Package feature provides a feature-gate implementation for capali.
package feature

import (
	"k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/component-base/featuregate"
)

const (
	// ACK enables ACK (Alibaba Container Service for Kubernetes) managed control plane support.
	// owner: @capali-maintainers
	// beta: v0.2
	ACK featuregate.Feature = "ACK"

	// MachinePool enables AliCloudManagedMachinePool support for ACK node pools.
	// owner: @capali-maintainers
	// beta: v0.2
	MachinePool featuregate.Feature = "MachinePool"

	// AutoControllerIdentityCreator creates the AliCloudClusterControllerIdentity singleton
	// automatically when an AliCloudCluster (or AliCloudManagedControlPlane) references it.
	// owner: @capali-maintainers
	// alpha: v0.3
	AutoControllerIdentityCreator featuregate.Feature = "AutoControllerIdentityCreator"
)

func init() {
	runtime.Must(Gates.Add(map[featuregate.Feature]featuregate.FeatureSpec{
		ACK:                           {Default: true, PreRelease: featuregate.Beta},
		MachinePool:                   {Default: true, PreRelease: featuregate.Beta},
		AutoControllerIdentityCreator: {Default: true, PreRelease: featuregate.Alpha},
	}))
}
