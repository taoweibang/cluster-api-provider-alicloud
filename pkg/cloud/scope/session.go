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
	"sync"

	"github.com/pkg/errors"

	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud"
)

var sessionCache sync.Map

type sessionCacheEntry struct {
	clients *cloud.AliCloudClients
}

// AliCloudSessionConfig holds the configuration for an AliCloud session.
type AliCloudSessionConfig struct {
	AccessKeyID     string
	AccessKeySecret string
	RegionID        string
}

// sessionForRegion returns cached or creates a new session for the given region.
func sessionForRegion(region string) (*cloud.AliCloudClients, error) {
	if s, ok := sessionCache.Load(region); ok {
		entry := s.(*sessionCacheEntry)
		return entry.clients, nil
	}

	if region == "" {
		return nil, errors.New("region is required")
	}

	clients := &cloud.AliCloudClients{}
	sessionCache.Store(region, &sessionCacheEntry{clients: clients})
	return clients, nil
}

// GlobalScopeParams defines the input for creating a GlobalScope.
type GlobalScopeParams struct {
	ControllerName string
	Region         string
}

// GlobalScope is a scope without cluster association, used for global operations.
type GlobalScope struct {
	controllerName string
	region         string
	clients        *cloud.AliCloudClients
}

// NewGlobalScope creates a new GlobalScope.
func NewGlobalScope(params GlobalScopeParams) (*GlobalScope, error) {
	clients, err := sessionForRegion(params.Region)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create AliCloud session")
	}

	return &GlobalScope{
		controllerName: params.ControllerName,
		region:         params.Region,
		clients:        clients,
	}, nil
}

// AliCloudClients returns the AliCloud SDK clients.
func (s *GlobalScope) AliCloudClients() *cloud.AliCloudClients {
	return s.clients
}

// ControllerName returns the name of the controller.
func (s *GlobalScope) ControllerName() string {
	return s.controllerName
}

// Region returns the region.
func (s *GlobalScope) Region() string {
	return s.region
}
