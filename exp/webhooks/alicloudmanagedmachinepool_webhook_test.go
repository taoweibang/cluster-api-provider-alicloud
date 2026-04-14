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

	expinfrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/exp/api/v1beta2"
)

func TestAliCloudManagedMachinePoolWebhook_Default(t *testing.T) {
	g := gomega.NewWithT(t)

	pool := &expinfrav1.AliCloudManagedMachinePool{
		Spec: expinfrav1.AliCloudManagedMachinePoolSpec{
			InstanceTypes: []string{"ecs.c7.xlarge"},
		},
	}

	w := &AliCloudManagedMachinePoolWebhook{}
	err := w.Default(context.Background(), pool)
	g.Expect(err).ToNot(gomega.HaveOccurred())

	// Defaults should be set.
	g.Expect(pool.Spec.ImageType).To(gomega.Equal(expinfrav1.AliyunLinux3ImageType))
	g.Expect(pool.Spec.InstanceChargeType).To(gomega.Equal(expinfrav1.PostPaidChargeType))
}

func TestAliCloudManagedMachinePoolWebhook_ValidateCreate(t *testing.T) {
	tests := []struct {
		name        string
		pool        *expinfrav1.AliCloudManagedMachinePool
		expectError bool
	}{
		{
			name: "valid pool",
			pool: &expinfrav1.AliCloudManagedMachinePool{
				Spec: expinfrav1.AliCloudManagedMachinePoolSpec{
					InstanceTypes: []string{"ecs.c7.xlarge"},
				},
			},
			expectError: false,
		},
		{
			name: "no instance types",
			pool: &expinfrav1.AliCloudManagedMachinePool{
				Spec: expinfrav1.AliCloudManagedMachinePoolSpec{},
			},
			expectError: true,
		},
		{
			name: "invalid scaling - min > max",
			pool: &expinfrav1.AliCloudManagedMachinePool{
				Spec: expinfrav1.AliCloudManagedMachinePoolSpec{
					InstanceTypes: []string{"ecs.c7.xlarge"},
					Scaling: &expinfrav1.ManagedMachinePoolScaling{
						MinSize: int32Ptr(5),
						MaxSize: int32Ptr(3),
					},
				},
			},
			expectError: true,
		},
		{
			name: "valid scaling",
			pool: &expinfrav1.AliCloudManagedMachinePool{
				Spec: expinfrav1.AliCloudManagedMachinePoolSpec{
					InstanceTypes: []string{"ecs.c7.xlarge"},
					Scaling: &expinfrav1.ManagedMachinePoolScaling{
						MinSize: int32Ptr(1),
						MaxSize: int32Ptr(10),
					},
				},
			},
			expectError: false,
		},
	}

	w := &AliCloudManagedMachinePoolWebhook{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			_, err := w.ValidateCreate(context.Background(), tt.pool)
			if tt.expectError {
				g.Expect(err).To(gomega.HaveOccurred())
			} else {
				g.Expect(err).ToNot(gomega.HaveOccurred())
			}
		})
	}
}

func TestAliCloudManagedMachinePoolWebhook_ValidateUpdate(t *testing.T) {
	tests := []struct {
		name        string
		old         *expinfrav1.AliCloudManagedMachinePool
		new         *expinfrav1.AliCloudManagedMachinePool
		expectError bool
	}{
		{
			name: "nodePoolName immutable when set",
			old: &expinfrav1.AliCloudManagedMachinePool{
				Spec: expinfrav1.AliCloudManagedMachinePoolSpec{
					NodePoolName:  "old-pool",
					InstanceTypes: []string{"ecs.c7.xlarge"},
				},
			},
			new: &expinfrav1.AliCloudManagedMachinePool{
				Spec: expinfrav1.AliCloudManagedMachinePoolSpec{
					NodePoolName:  "new-pool",
					InstanceTypes: []string{"ecs.c7.xlarge"},
				},
			},
			expectError: true,
		},
		{
			name: "valid update - instance type change allowed",
			old: &expinfrav1.AliCloudManagedMachinePool{
				Spec: expinfrav1.AliCloudManagedMachinePoolSpec{
					InstanceTypes: []string{"ecs.c7.xlarge"},
				},
			},
			new: &expinfrav1.AliCloudManagedMachinePool{
				Spec: expinfrav1.AliCloudManagedMachinePoolSpec{
					InstanceTypes: []string{"ecs.g7.xlarge"},
				},
			},
			expectError: false,
		},
	}

	w := &AliCloudManagedMachinePoolWebhook{}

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

func int32Ptr(i int32) *int32 { return &i }
