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

package v1beta2

import clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"

const (
	// PrincipalCredentialRetrievedCondition reports whether identity credentials were resolved successfully.
	PrincipalCredentialRetrievedCondition clusterv1beta1.ConditionType = "PrincipalCredentialRetrieved"
	// PrincipalCredentialRetrievalFailedReason is set when identity credential resolution fails.
	PrincipalCredentialRetrievalFailedReason = "PrincipalCredentialRetrievalFailed"
	// CredentialProviderBuildFailedReason is set when building the credential provider chain fails (e.g. STS).
	CredentialProviderBuildFailedReason = "CredentialProviderBuildFailed"

	// PrincipalUsageAllowedCondition reports whether the cluster namespace may use the identity chain.
	PrincipalUsageAllowedCondition clusterv1beta1.ConditionType = "PrincipalUsageAllowed"
	// PrincipalUsageUnauthorizedReason is set when the cluster namespace is not allowed to use the identity.
	PrincipalUsageUnauthorizedReason = "PrincipalUsageUnauthorized"
	// SourcePrincipalUsageUnauthorizedReason is set when a source identity in the chain denies the namespace.
	SourcePrincipalUsageUnauthorizedReason = "SourcePrincipalUsageUnauthorized"

	// VPCReadyCondition reports on the VPC infrastructure readiness.
	VPCReadyCondition clusterv1beta1.ConditionType = "VPCReady"
	// VPCCreationStartedReason is set when the VPC creation has started.
	VPCCreationStartedReason = "VPCCreationStarted"
	// VPCReconciliationFailedReason is set when VPC reconciliation fails.
	VPCReconciliationFailedReason = "VPCReconciliationFailed"

	// VSwitchesReadyCondition reports on the VSwitches readiness.
	VSwitchesReadyCondition clusterv1beta1.ConditionType = "VSwitchesReady"
	// VSwitchesReconciliationFailedReason is set when VSwitch reconciliation fails.
	VSwitchesReconciliationFailedReason = "VSwitchesReconciliationFailed"

	// ClusterSecurityGroupsReadyCondition reports on the security groups readiness.
	ClusterSecurityGroupsReadyCondition clusterv1beta1.ConditionType = "ClusterSecurityGroupsReady"
	// ClusterSecurityGroupReconciliationFailedReason is set when SG reconciliation fails.
	ClusterSecurityGroupReconciliationFailedReason = "SecurityGroupReconciliationFailed"

	// BastionHostReadyCondition reports on the bastion host readiness.
	BastionHostReadyCondition clusterv1beta1.ConditionType = "BastionHostReady"
	// BastionHostFailedReason is set when bastion creation fails.
	BastionHostFailedReason = "BastionHostFailed"

	// LoadBalancerReadyCondition reports on the SLB readiness.
	LoadBalancerReadyCondition clusterv1beta1.ConditionType = "LoadBalancerReady"
	// LoadBalancerFailedReason is set when SLB creation fails.
	LoadBalancerFailedReason = "LoadBalancerFailed"
	// WaitForDNSNameReason is set when waiting for the SLB DNS name.
	WaitForDNSNameReason = "WaitForDNSName"

	// NATGatewaysReadyCondition reports on the NAT Gateways readiness.
	NATGatewaysReadyCondition clusterv1beta1.ConditionType = "NATGatewaysReady"
	// NATGatewaysReconciliationFailedReason is set when NAT Gateway reconciliation fails.
	NATGatewaysReconciliationFailedReason = "NATGatewaysReconciliationFailed"
	// NATGatewaysCreationStartedReason is set when NAT Gateway creation has started.
	NATGatewaysCreationStartedReason = "NATGatewaysCreationStarted"

	// RouteTablesReadyCondition reports on the route tables readiness.
	RouteTablesReadyCondition clusterv1beta1.ConditionType = "RouteTablesReady"
	// RouteTableReconciliationFailedReason is set when route table reconciliation fails.
	RouteTableReconciliationFailedReason = "RouteTableReconciliationFailed"

	// EIPReadyCondition reports on the EIP readiness.
	EIPReadyCondition clusterv1beta1.ConditionType = "EIPReady"
	// EIPReconciliationFailedReason is set when EIP reconciliation fails.
	EIPReconciliationFailedReason = "EIPReconciliationFailed"

	// OSSBucketReadyCondition reports on the OSS bucket readiness.
	OSSBucketReadyCondition clusterv1beta1.ConditionType = "OSSBucketReady"
	// OSSBucketFailedReason is set when OSS bucket creation fails.
	OSSBucketFailedReason = "OSSBucketFailed"

	// InstanceReadyCondition reports on the ECS instance readiness.
	InstanceReadyCondition clusterv1beta1.ConditionType = "InstanceReady"
	// InstanceNotFoundReason is set when the instance is not found.
	InstanceNotFoundReason = "InstanceNotFound"
	// InstanceTerminatedReason is set when the instance has been terminated.
	InstanceTerminatedReason = "InstanceTerminated"
	// InstanceStoppedReason is set when the instance is stopped.
	InstanceStoppedReason = "InstanceStopped"
	// InstanceNotReadyReason is set when the instance is not ready.
	InstanceNotReadyReason = "InstanceNotReady"
	// InstanceProvisionStartedReason is set when instance provisioning starts.
	InstanceProvisionStartedReason = "InstanceProvisionStarted"
	// InstanceProvisionFailedReason is set when instance provisioning fails.
	InstanceProvisionFailedReason = "InstanceProvisionFailed"
	// WaitingForClusterInfrastructureReason is set while waiting for cluster infrastructure.
	WaitingForClusterInfrastructureReason = "WaitingForClusterInfrastructure"
	// WaitingForBootstrapDataReason is set while waiting for bootstrap data.
	WaitingForBootstrapDataReason = "WaitingForBootstrapData"

	// SecurityGroupsReadyCondition reports on the security groups for the machine.
	SecurityGroupsReadyCondition clusterv1beta1.ConditionType = "SecurityGroupsReady"

	// SLBAttachedCondition reports on whether the instance is registered with the SLB.
	SLBAttachedCondition clusterv1beta1.ConditionType = "SLBAttached"
)
