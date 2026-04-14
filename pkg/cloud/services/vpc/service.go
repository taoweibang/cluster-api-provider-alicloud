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

package vpc

import (
	"context"

	vpcsdk "github.com/alibabacloud-go/vpc-20160428/v7/client"
	"github.com/pkg/errors"

	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/scope"
)

// Service holds the VPC SDK client and cluster scope needed to reconcile
// networking resources (VPC, VSwitches, NAT Gateways, EIPs, route tables).
type Service struct {
	scope  scope.VPCScope
	client *vpcsdk.Client
}

// NewService creates a new VPC service with an SDK client for the scope's region.
func NewService(ctx context.Context, s *scope.ClusterScope) (*Service, error) {
	return newService(ctx, s)
}

// NewManagedService creates a new VPC service for use with an ACK managed control plane scope.
func NewManagedService(ctx context.Context, s *scope.ManagedControlPlaneScope) (*Service, error) {
	return newService(ctx, s)
}

func newService(ctx context.Context, s scope.VPCScope) (*Service, error) {
	config, err := s.OpenAPIConfig(ctx)
	if err != nil {
		return nil, errors.Wrap(err, "building openapi config for VPC")
	}

	client, err := vpcsdk.NewClient(config)
	if err != nil {
		return nil, errors.Wrap(err, "creating VPC SDK client")
	}

	return &Service{
		scope:  s,
		client: client,
	}, nil
}
