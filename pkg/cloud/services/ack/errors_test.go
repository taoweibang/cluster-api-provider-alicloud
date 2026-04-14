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
	"errors"
	"testing"

	"github.com/alibabacloud-go/tea/tea"
	"github.com/onsi/gomega"
)

func sdkErr(code string) *tea.SDKError {
	return &tea.SDKError{Code: &code}
}

func TestIsNotFound(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{"nil error", nil, false},
		{"non-SDK error", errors.New("some error"), false},
		{"ClusterNotFound code", sdkErr("ClusterNotFound"), true},
		{"NodePoolNotFound code", sdkErr("NodePoolNotFound"), true},
		{"contains NotFound", sdkErr("ResourceNotFound.Cluster"), true},
		{"contains ResourceNotFound", sdkErr("ResourceNotFoundError"), true},
		{"unrelated code", sdkErr("InvalidParameter"), false},
		{"throttling code", sdkErr("Throttling"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			g.Expect(isNotFound(tt.err)).To(gomega.Equal(tt.expected))
		})
	}
}

func TestIsThrottled(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{"nil error", nil, false},
		{"non-SDK error", errors.New("some error"), false},
		{"Throttling code", sdkErr("Throttling"), true},
		{"TooManyRequests code", sdkErr("TooManyRequests"), true},
		{"ServiceUnavailable code", sdkErr("ServiceUnavailable"), true},
		{"contains Throttling", sdkErr("Throttling.User"), true},
		{"unrelated code", sdkErr("InvalidParameter"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			g.Expect(isThrottled(tt.err)).To(gomega.Equal(tt.expected))
		})
	}
}

func TestIsInternalError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{"nil error", nil, false},
		{"non-SDK error", errors.New("some error"), false},
		{"InternalError code", sdkErr("InternalError"), true},
		{"5xx code prefix", sdkErr("500InternalError"), true},
		{"unrelated code", sdkErr("InvalidParameter"), false},
		{"NotFound code", sdkErr("ClusterNotFound"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			g.Expect(isInternalError(tt.err)).To(gomega.Equal(tt.expected))
		})
	}
}

func TestIsRetryable(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{"nil error", nil, false},
		{"Throttling is retryable", sdkErr("Throttling"), true},
		{"InternalError is retryable", sdkErr("InternalError"), true},
		{"NotFound is not retryable", sdkErr("ClusterNotFound"), false},
		{"InvalidParameter is not retryable", sdkErr("InvalidParameter"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			g.Expect(isRetryable(tt.err)).To(gomega.Equal(tt.expected))
		})
	}
}
