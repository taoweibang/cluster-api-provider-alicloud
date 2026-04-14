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
	"errors"
	"strings"

	"github.com/alibabacloud-go/tea/tea"
)

var terminalCodes = map[string]bool{
	"InvalidVpcId.NotFound":       true,
	"InvalidInstanceId.NotFound":  true,
	"InvalidVSwitchId.NotFound":   true,
	"InvalidImageId.NotFound":     true,
	"InvalidKeyPairName.NotFound": true,
}

var retryableCodes = map[string]bool{
	"Throttling":         true,
	"ServiceUnavailable": true,
	"InternalError":      true,
	"TaskConflict":       true,
	"OperationConflict":  true,
}

// IsNotFound returns true if the error indicates the resource was not found.
func IsNotFound(err error) bool {
	code := sdkErrorCode(err)
	return strings.HasSuffix(code, ".NotFound")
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

func sdkErrorCode(err error) string {
	var sdkErr *tea.SDKError
	if errors.As(err, &sdkErr) {
		return tea.StringValue(sdkErr.Code)
	}
	return ""
}
