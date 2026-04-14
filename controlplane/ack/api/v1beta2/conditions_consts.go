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
	// ACKControlPlaneReadyCondition indicates the ACK control plane is ready.
	ACKControlPlaneReadyCondition clusterv1beta1.ConditionType = "ACKControlPlaneReady"

	// ACKClusterCreatingReason is used when the ACK cluster is being created.
	ACKClusterCreatingReason = "ACKClusterCreating"

	// ACKClusterUpdatingReason is used when the ACK cluster is being updated.
	ACKClusterUpdatingReason = "ACKClusterUpdating"

	// ACKClusterDeletingReason is used when the ACK cluster is being deleted.
	ACKClusterDeletingReason = "ACKClusterDeleting"

	// ACKClusterNotReadyReason is used when the ACK cluster is not yet running.
	ACKClusterNotReadyReason = "ACKClusterNotReady"

	// ACKClusterFailedReason is used when the ACK cluster has failed.
	ACKClusterFailedReason = "ACKClusterFailed"

	// KubeconfigAvailableCondition indicates the kubeconfig for the ACK cluster is available.
	KubeconfigAvailableCondition clusterv1beta1.ConditionType = "KubeconfigAvailable"

	// KubeconfigUnavailableReason is used when the kubeconfig is not yet available.
	KubeconfigUnavailableReason = "KubeconfigUnavailable"

	// NetworkReadyCondition indicates the network for the ACK cluster is ready.
	NetworkReadyCondition clusterv1beta1.ConditionType = "NetworkReady"

	// SecurityGroupsReadyCondition indicates the security groups are ready.
	SecurityGroupsReadyCondition clusterv1beta1.ConditionType = "SecurityGroupsReady"
)
