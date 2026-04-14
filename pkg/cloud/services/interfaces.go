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

package services

import (
	"context"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/scope"
)

const (
	// TemporaryResourceID is the name used temporarily when creating resources.
	TemporaryResourceID = "temporary-resource-id"
	// AnyIPv4CidrBlock is the CIDR block to match all IPv4 addresses.
	AnyIPv4CidrBlock = "0.0.0.0/0"
)

// ECSInterface encapsulates the methods exposed to the machine actuator.
type ECSInterface interface {
	InstanceIfExists(id *string) (*infrav1.Instance, error)
	TerminateInstance(id string) error
	CreateInstance(ctx context.Context, scope *scope.MachineScope, userData []byte) (*infrav1.Instance, error)
	GetRunningInstanceByTags(scope *scope.MachineScope) (*infrav1.Instance, error)
	ReconcileBastion() error
	DeleteBastion() error
	// TerminateRemainingInstancesInClusterVPC removes ECS instances in the cluster VPC during teardown
	// (skipped when the VPC spec is explicitly tagged shared for this cluster).
	TerminateRemainingInstancesInClusterVPC() error
	// TryDeleteUnattachedENIsOnOwnedVSwitches deletes secondary/detached ENIs blocking VSwitch removal.
	TryDeleteUnattachedENIsOnOwnedVSwitches() error
}

// VPCInterface encapsulates the methods exposed to the cluster controller for network operations.
type VPCInterface interface {
	ReconcileNetwork() error
	DeleteNetwork() error
}

// SLBInterface encapsulates the methods exposed to the cluster and machine controller for load balancer operations.
type SLBInterface interface {
	ReconcileLoadbalancers(ctx context.Context) error
	DeleteLoadbalancers(ctx context.Context) error
	RegisterInstanceWithLoadBalancer(instanceID string) error
	DeregisterInstanceFromLoadBalancer(instanceID string) error
	IsInstanceRegisteredWithLoadBalancer(instanceID string) (bool, error)
}

// SecurityGroupInterface encapsulates the methods exposed to the cluster controller for security group operations.
type SecurityGroupInterface interface {
	ReconcileSecurityGroups() error
	DeleteSecurityGroups() error
}

// ACKInterface encapsulates the methods exposed to the ACK control plane controller.
type ACKInterface interface {
	ReconcileACKCluster(ctx context.Context) error
	DeleteACKCluster(ctx context.Context) error
}
