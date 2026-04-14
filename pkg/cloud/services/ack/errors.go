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

package ack

import (
	"strings"

	"github.com/alibabacloud-go/tea/tea"
)

// isNotFound returns true if the error indicates the ACK resource was not found.
func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	sdkErr, ok := err.(*tea.SDKError)
	if !ok {
		return false
	}
	code := ""
	if sdkErr.Code != nil {
		code = *sdkErr.Code
	}
	return strings.Contains(code, "NotFound") ||
		strings.Contains(code, "ResourceNotFound") ||
		code == "ClusterNotFound" ||
		code == "NodePoolNotFound"
}

// isThrottled returns true if the error is a throttling error that should be retried.
func isThrottled(err error) bool {
	if err == nil {
		return false
	}
	sdkErr, ok := err.(*tea.SDKError)
	if !ok {
		return false
	}
	code := ""
	if sdkErr.Code != nil {
		code = *sdkErr.Code
	}
	return strings.Contains(code, "Throttling") ||
		strings.Contains(code, "TooManyRequests") ||
		code == "ServiceUnavailable"
}

// isInternalError returns true if the error is a transient server error.
func isInternalError(err error) bool {
	if err == nil {
		return false
	}
	sdkErr, ok := err.(*tea.SDKError)
	if !ok {
		return false
	}
	code := ""
	if sdkErr.Code != nil {
		code = *sdkErr.Code
	}
	return code == "InternalError" || strings.HasPrefix(code, "5")
}

// isRetryable returns true if the error is transient and the operation should be retried.
func isRetryable(err error) bool {
	return isThrottled(err) || isInternalError(err)
}
