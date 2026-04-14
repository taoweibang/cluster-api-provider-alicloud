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

package webhooks

import (
	"context"
	"testing"

	"github.com/onsi/gomega"

	ackv1beta2 "sigs.k8s.io/cluster-api-provider-alicloud/v2/controlplane/ack/api/v1beta2"
)

func TestAliCloudManagedControlPlaneWebhook_Default(t *testing.T) {
	g := gomega.NewWithT(t)

	mcp := &ackv1beta2.AliCloudManagedControlPlane{
		Spec: ackv1beta2.AliCloudManagedControlPlaneSpec{
			Region: "cn-hangzhou",
		},
	}

	w := &AliCloudManagedControlPlaneWebhook{}
	err := w.Default(context.Background(), mcp)
	g.Expect(err).ToNot(gomega.HaveOccurred())

	// Defaults should be set.
	g.Expect(mcp.Spec.ClusterType).To(gomega.Equal(ackv1beta2.ManagedKubernetesClusterType))
	g.Expect(mcp.Spec.EndpointAccess.Public).ToNot(gomega.BeNil())
	g.Expect(*mcp.Spec.EndpointAccess.Public).To(gomega.BeTrue())
	g.Expect(mcp.Spec.EndpointAccess.Private).ToNot(gomega.BeNil())
	g.Expect(*mcp.Spec.EndpointAccess.Private).To(gomega.BeTrue())
}

func TestAliCloudManagedControlPlaneWebhook_ValidateCreate(t *testing.T) {
	tests := []struct {
		name        string
		mcp         *ackv1beta2.AliCloudManagedControlPlane
		expectError bool
	}{
		{
			name: "valid control plane",
			mcp: &ackv1beta2.AliCloudManagedControlPlane{
				Spec: ackv1beta2.AliCloudManagedControlPlaneSpec{
					Region: "cn-hangzhou",
				},
			},
			expectError: false,
		},
		{
			name: "missing region",
			mcp: &ackv1beta2.AliCloudManagedControlPlane{
				Spec: ackv1beta2.AliCloudManagedControlPlaneSpec{},
			},
			expectError: true,
		},
		{
			name: "invalid version format",
			mcp: &ackv1beta2.AliCloudManagedControlPlane{
				Spec: ackv1beta2.AliCloudManagedControlPlaneSpec{
					Region:  "cn-hangzhou",
					Version: strPtr("invalid-version!"),
				},
			},
			expectError: true,
		},
		{
			name: "valid version format",
			mcp: &ackv1beta2.AliCloudManagedControlPlane{
				Spec: ackv1beta2.AliCloudManagedControlPlaneSpec{
					Region:  "cn-hangzhou",
					Version: strPtr("1.28.9-aliyun.1"),
				},
			},
			expectError: false,
		},
		{
			name: "both endpoints disabled",
			mcp: &ackv1beta2.AliCloudManagedControlPlane{
				Spec: ackv1beta2.AliCloudManagedControlPlaneSpec{
					Region: "cn-hangzhou",
					EndpointAccess: ackv1beta2.ACKEndpointAccess{
						Public:  boolPtr(false),
						Private: boolPtr(false),
					},
				},
			},
			expectError: true,
		},
	}

	w := &AliCloudManagedControlPlaneWebhook{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			_, err := w.ValidateCreate(context.Background(), tt.mcp)
			if tt.expectError {
				g.Expect(err).To(gomega.HaveOccurred())
			} else {
				g.Expect(err).ToNot(gomega.HaveOccurred())
			}
		})
	}
}

func TestAliCloudManagedControlPlaneWebhook_ValidateUpdate(t *testing.T) {
	tests := []struct {
		name        string
		old         *ackv1beta2.AliCloudManagedControlPlane
		new         *ackv1beta2.AliCloudManagedControlPlane
		expectError bool
	}{
		{
			name: "region is immutable",
			old: &ackv1beta2.AliCloudManagedControlPlane{
				Spec: ackv1beta2.AliCloudManagedControlPlaneSpec{Region: "cn-hangzhou"},
			},
			new: &ackv1beta2.AliCloudManagedControlPlane{
				Spec: ackv1beta2.AliCloudManagedControlPlaneSpec{Region: "cn-beijing"},
			},
			expectError: true,
		},
		{
			name: "clusterType is immutable",
			old: &ackv1beta2.AliCloudManagedControlPlane{
				Spec: ackv1beta2.AliCloudManagedControlPlaneSpec{
					Region:      "cn-hangzhou",
					ClusterType: ackv1beta2.ManagedKubernetesClusterType,
				},
			},
			new: &ackv1beta2.AliCloudManagedControlPlane{
				Spec: ackv1beta2.AliCloudManagedControlPlaneSpec{
					Region:      "cn-hangzhou",
					ClusterType: ackv1beta2.ServerlessKubernetesClusterType,
				},
			},
			expectError: true,
		},
		{
			name: "valid update - version change allowed",
			old: &ackv1beta2.AliCloudManagedControlPlane{
				Spec: ackv1beta2.AliCloudManagedControlPlaneSpec{
					Region:  "cn-hangzhou",
					Version: strPtr("1.27.9-aliyun.1"),
				},
			},
			new: &ackv1beta2.AliCloudManagedControlPlane{
				Spec: ackv1beta2.AliCloudManagedControlPlaneSpec{
					Region:  "cn-hangzhou",
					Version: strPtr("1.28.9-aliyun.1"),
				},
			},
			expectError: false,
		},
	}

	w := &AliCloudManagedControlPlaneWebhook{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			_, err := w.ValidateUpdate(context.Background(), tt.old, tt.new)
			if tt.expectError {
				g.Expect(err).To(gomega.HaveOccurred())
			} else {
				g.Expect(err).ToNot(gomega.HaveOccurred())
			}
		})
	}
}

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }
