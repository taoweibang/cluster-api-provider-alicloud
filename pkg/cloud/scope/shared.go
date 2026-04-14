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
	"strings"

	"github.com/pkg/errors"
)

var (
	// ErrEmptyProviderID indicates the provider ID is empty.
	ErrEmptyProviderID = errors.New("providerID is empty")
)

// ProviderID represents a parsed AliCloud provider ID.
//
// CAPALI uses the CCM-compatible format: alicloud://<region>.<instance-id>
// This is parsed by cloud-provider-alibaba-cloud's NodeFromProviderID which expects
// either "<region>.<instanceID>" or "alicloud://<region>.<instanceID>".
//
// Legacy format alicloud://<zone>/<instance-id> is also accepted for backward compatibility.
type ProviderID struct {
	zone       string
	instanceID string
}

// NewProviderID parses a provider ID string.
// Accepts two formats:
//   - alicloud://<region>.<instanceID>  (canonical, CCM-compatible)
//   - alicloud://<zone>/<instanceID>    (legacy, backward-compat only)
func NewProviderID(providerID string) (*ProviderID, error) {
	if providerID == "" {
		return nil, ErrEmptyProviderID
	}

	const prefix = "alicloud://"
	if len(providerID) <= len(prefix) {
		return nil, errors.Errorf("invalid provider ID format: %q", providerID)
	}

	trimmed := providerID[len(prefix):]

	// Canonical CCM format: <region>.<instanceID>
	if dotIdx := strings.LastIndex(trimmed, "."); dotIdx >= 0 {
		return &ProviderID{
			zone:       trimmed[:dotIdx],
			instanceID: trimmed[dotIdx+1:],
		}, nil
	}

	// Legacy format: <zone>/<instanceID>
	for i := len(trimmed) - 1; i >= 0; i-- {
		if trimmed[i] == '/' {
			return &ProviderID{
				zone:       trimmed[:i],
				instanceID: trimmed[i+1:],
			}, nil
		}
	}

	return nil, errors.Errorf("invalid provider ID format, missing region.instanceID or zone/instanceID: %q", providerID)
}

// ID returns the instance ID from the provider ID.
func (p *ProviderID) ID() string {
	return p.instanceID
}

// Zone returns the region or availability zone from the provider ID.
func (p *ProviderID) Zone() string {
	return p.zone
}
