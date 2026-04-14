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

// instanceCCMPolicy returns the RAM policy for ECS instances that run the
// Alibaba Cloud Controller Manager (CCM): kubelet/node processes assume this
// role via the instance metadata service. It must not include CAPALI
// provisioning APIs (RunInstances, CreateVpc, ram:PassRole, etc.).
func instanceCCMPolicy() string {
	return `{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "ecs:DescribeInstances",
        "ecs:DescribeInstanceAttribute",
        "ecs:DescribeInstanceTypes",
        "ecs:DescribeDisks",
        "ecs:DescribeSecurityGroups",
        "ecs:DescribeSecurityGroupAttribute",
        "ecs:DescribeNetworkInterfaces",
        "ecs:ModifyNetworkInterfaceAttribute"
      ],
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": [
        "vpc:DescribeVpcs",
        "vpc:DescribeVSwitches",
        "vpc:DescribeRouteTables",
        "vpc:DescribeRouteTableList",
        "vpc:DescribeRouteEntryList"
      ],
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": [
        "slb:DescribeLoadBalancers",
        "slb:DescribeLoadBalancerAttribute",
        "slb:DescribeTags",
        "slb:DescribeVServerGroups",
        "slb:DescribeVServerGroupAttribute",
        "slb:AddVServerGroupBackendServers",
        "slb:RemoveVServerGroupBackendServers",
        "slb:CreateLoadBalancer",
        "slb:DeleteLoadBalancer",
        "slb:SetLoadBalancerStatus",
        "slb:AddTags",
        "slb:RemoveTags",
        "slb:DescribeLoadBalancerTCPListenerAttribute",
        "slb:CreateLoadBalancerTCPListener",
        "slb:DeleteLoadBalancerListener",
        "slb:StartLoadBalancerListener",
        "slb:StopLoadBalancerListener",
        "slb:DescribeListeners"
      ],
      "Resource": "*"
    }
  ]
}`
}

// ControlPlanePolicy returns the policy attached to the RAM role used by
// control-plane ECS instances (AliCloudMachineTemplate ramRoleName). Same as
// NodePolicy today: both run CCM against AliCloud APIs from the node.
func ControlPlanePolicy() string {
	return instanceCCMPolicy()
}

// NodePolicy returns the policy attached to the RAM role used by worker ECS
// instances (CCM on workers).
func NodePolicy() string {
	return instanceCCMPolicy()
}

// ACKReconcilePolicy returns the RAM policy for principals that reconcile
// ACK managed clusters from the management cluster via AliCloudClusterRoleIdentity
// or AliCloudClusterStaticIdentity. Covers CS (Container Service) cluster and
// node pool lifecycle, plus VPC/security group reconciliation performed by CAPALI.
//
// Does NOT include ECS RunInstances or SLB — ACK manages compute and load
// balancers internally. Includes ram:PassRole for node pool instance role
// assignment.
func ACKReconcilePolicy() string {
	return `{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "cs:CreateCluster",
        "cs:DeleteCluster",
        "cs:DescribeClusterDetail",
        "cs:DescribeClusterUserKubeconfig",
        "cs:CreateClusterNodePool",
        "cs:DescribeClusterNodePools",
        "cs:DescribeClusterNodePoolDetail",
        "cs:ModifyClusterNodePool",
        "cs:DeleteClusterNodepool",
        "cs:ScaleClusterNodePool",
        "cs:GetClusterAddonInstance",
        "cs:DescribeClusterResources"
      ],
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": "ram:PassRole",
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": [
        "ecs:DescribeSecurityGroups",
        "ecs:DescribeSecurityGroupAttribute",
        "ecs:CreateSecurityGroup",
        "ecs:DeleteSecurityGroup",
        "ecs:AuthorizeSecurityGroup",
        "ecs:RevokeSecurityGroup",
        "ecs:RevokeSecurityGroupEgress",
        "ecs:DescribeSecurityGroupReferences",
        "ecs:TagResources",
        "ecs:ListTagResources"
      ],
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": [
        "vpc:DescribeVpcs",
        "vpc:CreateVpc",
        "vpc:DeleteVpc",
        "vpc:DescribeVSwitches",
        "vpc:CreateVSwitch",
        "vpc:DeleteVSwitch",
        "vpc:DescribeNatGateways",
        "vpc:CreateNatGateway",
        "vpc:DeleteNatGateway",
        "vpc:DescribeSnatTableEntries",
        "vpc:CreateSnatEntry",
        "vpc:DeleteSnatEntry",
        "vpc:DescribeEipAddresses",
        "vpc:AllocateEipAddress",
        "vpc:AssociateEipAddress",
        "vpc:UnassociateEipAddress",
        "vpc:ReleaseEipAddress",
        "vpc:DescribeRouteTables",
        "vpc:DescribeRouteTableList",
        "vpc:DescribeRouteEntryList",
        "vpc:CreateRouteEntry",
        "vpc:DeleteRouteEntry",
        "vpc:TagResources"
      ],
      "Resource": "*"
    }
  ]
}`
}

// WorkloadReconcilePolicy returns the RAM policy for principals that reconcile
// self-managed clusters from the management cluster: CAPALI using
// AliCloudClusterStaticIdentity, or the target role of AliCloudClusterRoleIdentity
// after STS AssumeRole. This is not attachable to ECS instance roles trusted
// only by ecs.aliyuncs.com for CCM — use ControlPlanePolicy / NodePolicy there.
//
// Includes ram:PassRole so RunInstances can attach instance RAM roles
// (InvalidUser.PassRoleForbidden otherwise).
func WorkloadReconcilePolicy() string {
	return `{
  "Version": "1",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "ecs:DescribeInstances",
        "ecs:DescribeInstanceAttribute",
        "ecs:DescribeInstanceTypes",
        "ecs:DescribeImages",
        "ecs:DescribeDisks",
        "ecs:DescribeSecurityGroups",
        "ecs:DescribeSecurityGroupAttribute",
        "ecs:CreateSecurityGroup",
        "ecs:DeleteSecurityGroup",
        "ecs:AuthorizeSecurityGroup",
        "ecs:AuthorizeSecurityGroupEgress",
        "ecs:RevokeSecurityGroup",
        "ecs:RevokeSecurityGroupEgress",
        "ecs:RunInstances",
        "ecs:StartInstance",
        "ecs:StopInstance",
        "ecs:DeleteInstance",
        "ecs:TagResources",
        "ecs:ListTagResources",
        "ecs:DescribeDeploymentSets",
        "ecs:CreateDeploymentSet",
        "ecs:AddInstancesToDeploymentSet",
        "ecs:DescribeNetworkInterfaces",
        "ecs:ModifyNetworkInterfaceAttribute"
      ],
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": "ram:PassRole",
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": [
        "vpc:DescribeVpcs",
        "vpc:CreateVpc",
        "vpc:DeleteVpc",
        "vpc:DescribeVSwitches",
        "vpc:CreateVSwitch",
        "vpc:DeleteVSwitch",
        "vpc:DescribeNatGateways",
        "vpc:CreateNatGateway",
        "vpc:DeleteNatGateway",
        "vpc:DescribeSnatTableEntries",
        "vpc:CreateSnatEntry",
        "vpc:DeleteSnatEntry",
        "vpc:DescribeEipAddresses",
        "vpc:AllocateEipAddress",
        "vpc:AssociateEipAddress",
        "vpc:UnassociateEipAddress",
        "vpc:ReleaseEipAddress",
        "vpc:DescribeRouteTables",
        "vpc:DescribeRouteTableList",
        "vpc:DescribeRouteEntryList",
        "vpc:CreateRouteEntry",
        "vpc:DeleteRouteEntry",
        "vpc:TagResources"
      ],
      "Resource": "*"
    },
    {
      "Effect": "Allow",
      "Action": [
        "slb:DescribeHealthStatus",
        "slb:DescribeLoadBalancers",
        "slb:AddBackendServers",
        "slb:RemoveBackendServers",
        "slb:CreateLoadBalancer",
        "slb:DeleteLoadBalancer",
        "slb:SetLoadBalancerStatus",
        "slb:DescribeLoadBalancerAttribute",
        "slb:SetLoadBalancerName",
        "slb:AddTags",
        "slb:DescribeTags",
        "slb:RemoveTags",
        "slb:DescribeVServerGroups",
        "slb:CreateVServerGroup",
        "slb:DeleteVServerGroup",
        "slb:AddVServerGroupBackendServers",
        "slb:RemoveVServerGroupBackendServers",
        "slb:SetVServerGroupAttribute",
        "slb:DescribeVServerGroupAttribute",
        "slb:DescribeLoadBalancerTCPListenerAttribute",
        "slb:CreateLoadBalancerTCPListener",
        "slb:DeleteLoadBalancerListener",
        "slb:StartLoadBalancerListener",
        "slb:StopLoadBalancerListener",
        "slb:DescribeListeners"
      ],
      "Resource": "*"
    }
  ]
}`
}
