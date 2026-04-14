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

package ram

import (
	"strings"
	"testing"
)

func TestControlPlanePolicyMatchesNodePolicy(t *testing.T) {
	if ControlPlanePolicy() != NodePolicy() {
		t.Fatal("ControlPlanePolicy and NodePolicy must match (both ECS instance CCM roles)")
	}
}

func TestInstanceCCMPolicyExcludesProvisioning(t *testing.T) {
	p := NodePolicy()
	for _, forbidden := range []string{"ecs:RunInstances", "ram:PassRole", "vpc:CreateVpc"} {
		if strings.Contains(p, forbidden) {
			t.Errorf("instance CCM policy must not contain %q", forbidden)
		}
	}
}

func TestWorkloadReconcilePolicyIncludesProvisioning(t *testing.T) {
	p := WorkloadReconcilePolicy()
	for _, need := range []string{"ecs:RunInstances", "ram:PassRole", "vpc:CreateVpc"} {
		if !strings.Contains(p, need) {
			t.Errorf("workload reconcile policy should contain %q", need)
		}
	}
}

func TestACKReconcilePolicyIncludesCSActions(t *testing.T) {
	p := ACKReconcilePolicy()
	for _, need := range []string{
		"cs:CreateCluster", "cs:DeleteCluster", "cs:DescribeClusterDetail",
		"cs:CreateClusterNodePool", "cs:DeleteClusterNodepool",
		"ram:PassRole", "vpc:CreateVpc",
	} {
		if !strings.Contains(p, need) {
			t.Errorf("ACK reconcile policy should contain %q", need)
		}
	}
}

func TestACKReconcilePolicyExcludesECSCompute(t *testing.T) {
	p := ACKReconcilePolicy()
	for _, forbidden := range []string{"ecs:RunInstances", "slb:CreateLoadBalancer"} {
		if strings.Contains(p, forbidden) {
			t.Errorf("ACK reconcile policy must not contain %q (ACK manages compute/SLB)", forbidden)
		}
	}
}
