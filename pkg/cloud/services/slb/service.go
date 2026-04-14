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

package slb

import (
	"context"

	slbsdk "github.com/alibabacloud-go/slb-20140515/v4/client"
	"github.com/pkg/errors"

	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/scope"
)

// Service holds the SLB SDK client and cluster scope needed to reconcile
// load balancer resources.
type Service struct {
	scope  scope.SLBScope
	client *slbsdk.Client
}

// NewService creates a new SLB service with an SDK client for the scope's region.
func NewService(ctx context.Context, s scope.SLBScope) (*Service, error) {
	config, err := s.OpenAPIConfig(ctx)
	if err != nil {
		return nil, errors.Wrap(err, "building openapi config for SLB")
	}

	client, err := slbsdk.NewClient(config)
	if err != nil {
		return nil, errors.Wrap(err, "creating SLB SDK client")
	}

	return &Service{
		scope:  s,
		client: client,
	}, nil
}
