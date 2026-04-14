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

package securitygroup

import (
	"context"

	ecssdk "github.com/alibabacloud-go/ecs-20140526/v4/client"
	"github.com/pkg/errors"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/scope"
)

// Service holds the ECS SDK client (security groups are managed via the ECS API)
// and cluster scope needed to reconcile security group resources.
type Service struct {
	scope  scope.VPCScope
	client *ecssdk.Client
	roles  []infrav1.SecurityGroupRole
}

// NewService creates a new SecurityGroup service with an SDK client for the scope's region.
func NewService(ctx context.Context, s *scope.ClusterScope) (*Service, error) {
	return newService(ctx, s, nil)
}

// NewManagedService creates a new SecurityGroup service for use with an ACK managed control plane scope.
func NewManagedService(ctx context.Context, s *scope.ManagedControlPlaneScope, roles []infrav1.SecurityGroupRole) (*Service, error) {
	return newService(ctx, s, roles)
}

func newService(ctx context.Context, s scope.VPCScope, roles []infrav1.SecurityGroupRole) (*Service, error) {
	config, err := s.OpenAPIConfig(ctx)
	if err != nil {
		return nil, errors.Wrap(err, "building openapi config for SecurityGroup")
	}

	client, err := ecssdk.NewClient(config)
	if err != nil {
		return nil, errors.Wrap(err, "creating ECS SDK client for SecurityGroup")
	}

	return &Service{
		scope:  s,
		client: client,
		roles:  roles,
	}, nil
}
