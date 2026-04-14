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

import "fmt"

// Bastion defines a bastion host.
type Bastion struct {
	// Enabled allows this provider to create a bastion host instance.
	// +optional
	Enabled bool `json:"enabled"`

	// DisableIngressRules will ensure there are no Ingress rules in the bastion host's security group.
	// +optional
	DisableIngressRules bool `json:"disableIngressRules,omitempty"`

	// AllowedCIDRBlocks is a list of CIDR blocks allowed to access the bastion host.
	// +optional
	AllowedCIDRBlocks CidrBlocks `json:"allowedCIDRBlocks,omitempty"`

	// InstanceType will use the specified ECS instance type for the bastion.
	// Defaults to ecs.t6-c1m1.large.
	InstanceType string `json:"instanceType,omitempty"`

	// ImageID will use the specified image to boot the bastion.
	// +optional
	ImageID string `json:"imageID,omitempty"`
}

// Validate validates the Bastion configuration.
func (b *Bastion) Validate() error {
	if b.DisableIngressRules && len(b.AllowedCIDRBlocks) > 0 {
		return fmt.Errorf("disableIngressRules cannot be set when allowedCIDRBlocks is not empty")
	}
	return nil
}
