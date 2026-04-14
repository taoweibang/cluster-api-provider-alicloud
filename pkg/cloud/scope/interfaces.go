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
	"context"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/go-logr/logr"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

// ECSScope is implemented by ClusterScope for ECS operations.
type ECSScope = *ClusterScope

// SLBScope is implemented by ClusterScope for SLB operations.
type SLBScope = *ClusterScope

// VPCScope is the scope interface for VPC and SecurityGroup service operations.
// Both ClusterScope and ManagedControlPlaneScope satisfy this interface.
type VPCScope interface {
	// GetLogger returns the underlying logr.Logger.
	GetLogger() logr.Logger

	// Info logs a non-error message.
	Info(msg string, keysAndValues ...interface{})

	// Error logs an error.
	Error(err error, msg string, keysAndValues ...interface{})

	OpenAPIConfig(ctx context.Context) (*openapi.Config, error)

	Name() string
	Namespace() string
	Region() string
	KubernetesClusterName() string

	AdditionalTags() infrav1.Tags
	SecurityGroupOverrides() map[infrav1.SecurityGroupRole]string
	VPC() *infrav1.VPCSpec
	Network() *infrav1.NetworkStatus
	VSwitches() infrav1.VSwitches
	SetVSwitches(vswitches infrav1.VSwitches)
	PatchObject() error
}
