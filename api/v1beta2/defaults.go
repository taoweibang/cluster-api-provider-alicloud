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

const (
	// DefaultBastionInstanceType is the default ECS instance type for the bastion host.
	DefaultBastionInstanceType = "ecs.t6-c1m1.large"
)

// SetDefaultsAliCloudCluster sets defaults for AliCloudCluster.
func SetDefaultsAliCloudCluster(c *AliCloudCluster) {
	if c.Spec.IdentityRef == nil {
		c.Spec.IdentityRef = &AliCloudIdentityReference{
			Kind: ControllerIdentityKind,
			Name: AliCloudClusterControllerIdentityName,
		}
	}
	if c.Spec.ControlPlaneLoadBalancer == nil {
		c.Spec.ControlPlaneLoadBalancer = &AliCloudSLBSpec{}
	}
	if c.Spec.ControlPlaneLoadBalancer.Scheme == nil {
		scheme := SLBSchemeInternet
		c.Spec.ControlPlaneLoadBalancer.Scheme = &scheme
	}
	SetDefaultsBastion(&c.Spec.Bastion)
}

// SetDefaultsBastion sets defaults for the bastion host.
func SetDefaultsBastion(bastion *Bastion) {
	if bastion.InstanceType == "" {
		bastion.InstanceType = DefaultBastionInstanceType
	}
	if len(bastion.AllowedCIDRBlocks) == 0 {
		bastion.AllowedCIDRBlocks = CidrBlocks{"0.0.0.0/0"}
	}
}
