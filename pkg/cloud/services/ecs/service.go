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

package ecs

import (
	"context"

	ecssdk "github.com/alibabacloud-go/ecs-20140526/v4/client"
	"github.com/pkg/errors"

	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/scope"
)

// Service holds the ECS SDK client and cluster scope needed to reconcile
// ECS resources (instances, images, bastion).
type Service struct {
	scope  scope.ECSScope
	client *ecssdk.Client
}

// NewService creates a new ECS service with an SDK client for the scope's region.
func NewService(ctx context.Context, s scope.ECSScope) (*Service, error) {
	config, err := s.OpenAPIConfig(ctx)
	if err != nil {
		return nil, errors.Wrap(err, "building openapi config for ECS")
	}

	client, err := ecssdk.NewClient(config)
	if err != nil {
		return nil, errors.Wrap(err, "creating ECS SDK client")
	}

	return &Service{
		scope:  s,
		client: client,
	}, nil
}
