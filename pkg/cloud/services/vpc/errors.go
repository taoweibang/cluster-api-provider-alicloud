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
	"errors"
	"strings"

	"github.com/alibabacloud-go/tea/tea"
)

var terminalCodes = map[string]bool{
	"InvalidVpcId.NotFound":        true,
	"InvalidVSwitchId.NotFound":    true,
	"InvalidNatGatewayId.NotFound": true,
	"InvalidAllocationId.NotFound": true,
	"InvalidRouteTableId.NotFound": true,
}

// deleteNotFoundCodes are API error codes that mean "resource already gone" on delete/describe.
var deleteNotFoundCodes = map[string]bool{
	"IncorrectVSwitchId":          true, // DeleteVSwitch 404 when VSwitch was already removed
	"InvalidSnatEntryId.NotFound": true,
}

var retryableCodes = map[string]bool{
	"Throttling":         true,
	"ServiceUnavailable": true,
	"InternalError":      true,
	"TaskConflict":       true,
	"OperationConflict":  true,
	"IncorrectStatus":    true,
	// Describe/Delete may return this while the NAT is already in a deleting state (async teardown).
	"IncorrectStatus.NatGateway": true,
	// EIP may be transitioning (e.g. after SNAT removal) or still referenced briefly; retry unbind/release.
	"IncorrectEipStatus": true,
}

// IsNotFound returns true if the error indicates the resource was not found.
func IsNotFound(err error) bool {
	code := sdkErrorCode(err)
	if strings.HasSuffix(code, ".NotFound") {
		return true
	}
	return deleteNotFoundCodes[code]
}

// IsDependencyViolationNetworkInterface is true when a VSwitch delete is blocked because ENIs
// are still attached (common briefly after SLB removal or while ECS instances terminate).
func IsDependencyViolationNetworkInterface(err error) bool {
	if err == nil {
		return false
	}
	var sdkErr *tea.SDKError
	if errors.As(err, &sdkErr) && tea.StringValue(sdkErr.Code) == "DependencyViolation.NetworkInterface" {
		return true
	}
	// Fallback: some SDK paths stringify the code without exposing *tea.SDKError in the unwrap chain.
	return strings.Contains(err.Error(), "DependencyViolation.NetworkInterface")
}

// IsTerminal returns true if the error is terminal and should not be retried.
func IsTerminal(err error) bool {
	code := sdkErrorCode(err)
	if terminalCodes[code] {
		return true
	}
	if strings.HasPrefix(code, "InvalidParameter") {
		return true
	}
	return false
}

// IsRetryable returns true if the error is transient and the operation may succeed on retry.
func IsRetryable(err error) bool {
	code := sdkErrorCode(err)
	return retryableCodes[code]
}

// IsNATGatewayDeletingAtAPI returns true when DeleteNatGateway is rejected because the NAT is
// already being deleted (idempotent delete / concurrent reconcile).
func IsNATGatewayDeletingAtAPI(err error) bool {
	return sdkErrorCode(err) == "IncorrectStatus.NatGateway"
}

func sdkErrorCode(err error) string {
	var sdkErr *tea.SDKError
	if errors.As(err, &sdkErr) {
		return tea.StringValue(sdkErr.Code)
	}
	return ""
}
