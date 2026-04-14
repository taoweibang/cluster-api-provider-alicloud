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
	"context"

	cssdk "github.com/alibabacloud-go/cs-20151215/v7/client"
	"github.com/pkg/errors"

	expinfrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/exp/api/v1beta2"
)

const (
	// NodePoolStateActive is the active/running state for a node pool.
	NodePoolStateActive = "active"
	// NodePoolStateScaling is when the node pool is scaling.
	NodePoolStateScaling = "scaling"
	// NodePoolStateDeleting is when the node pool is being deleted.
	NodePoolStateDeleting = "deleting"
)

// ReconcileNodePool creates or updates a node pool for an AliCloudManagedMachinePool.
// replicas is the desired replica count from the owning MachinePool; may be nil.
func (s *Service) ReconcileNodePool(ctx context.Context, pool *expinfrav1.AliCloudManagedMachinePool, replicas *int32) error {
	clusterID := s.scope.ACKClusterID()
	if clusterID == "" {
		return errors.New("ACK cluster ID is not set, cannot reconcile node pool")
	}

	s.scope.Info("Reconciling ACK node pool", "nodepool", pool.Name)

	nodepoolName := pool.Spec.NodePoolName
	if nodepoolName == "" {
		nodepoolName = pool.Name
	}

	existingResp, err := s.api.DescribeNodePools(clusterID, nodepoolName)
	if err != nil && !isNotFound(err) {
		return errors.Wrap(err, "listing node pools")
	}

	// Find existing node pool with matching name.
	if existingResp != nil && existingResp.Body != nil {
		for _, np := range existingResp.Body.Nodepools {
			if np.NodepoolInfo != nil && np.NodepoolInfo.Name != nil && *np.NodepoolInfo.Name == nodepoolName {
				nodepoolID := ""
				if np.NodepoolInfo.NodepoolId != nil {
					nodepoolID = *np.NodepoolInfo.NodepoolId
				}
				pool.Status.NodePoolID = nodepoolID
				return s.reconcileExistingNodePool(ctx, pool, np)
			}
		}
	}

	// No existing node pool found; create one.
	return s.createNodePool(ctx, clusterID, pool, nodepoolName, replicas)
}

func (s *Service) reconcileExistingNodePool(_ context.Context, pool *expinfrav1.AliCloudManagedMachinePool, existing *cssdk.DescribeClusterNodePoolsResponseBodyNodepools) error {
	if existing.Status == nil {
		return nil
	}

	state := ""
	if existing.Status.State != nil {
		state = *existing.Status.State
	}

	s.scope.Info("ACK node pool state", "nodepool", pool.Name, "state", state)

	switch state {
	case NodePoolStateActive:
		pool.Status.Ready = true
		if existing.Status.TotalNodes != nil {
			pool.Status.Replicas = int32(*existing.Status.TotalNodes)
		}
	case "failed", NodePoolStateDeleting:
		// A failed node pool cannot recover; clear the local status ID so the
		// next reconcile will detect that the pool is gone and create a new one.
		// The actual ACK-side deletion is expected to have been triggered externally
		// or will complete as the deleting state transitions.
		s.scope.Info("ACK node pool is in failed/deleting state, clearing ID", "nodepool", pool.Name, "state", state)
		pool.Status.NodePoolID = ""
		pool.Status.Ready = false
	default:
		pool.Status.Ready = false
	}

	return nil
}

func (s *Service) createNodePool(_ context.Context, clusterID string, pool *expinfrav1.AliCloudManagedMachinePool, nodepoolName string, replicas *int32) error {
	s.scope.Info("Creating ACK node pool", "nodepool", nodepoolName)

	instanceTypes := make([]*string, len(pool.Spec.InstanceTypes))
	for i, t := range pool.Spec.InstanceTypes {
		it := t
		instanceTypes[i] = &it
	}

	vswitchIDs := make([]*string, len(pool.Spec.VSwitchIDs))
	for i, v := range pool.Spec.VSwitchIDs {
		vs := v
		vswitchIDs[i] = &vs
	}

	chargeType := string(pool.Spec.InstanceChargeType)
	imageType := string(pool.Spec.ImageType)

	// Default system disk to cloud_essd (PL0) which is widely supported on most
	// modern ECS families (c7, g7, r7, etc.). Users can override via spec.
	systemDiskCategory := "cloud_essd"
	systemDiskSize := int64(120)

	// Derive desired, min, and max node counts.
	desiredSize := int64(1)
	minSize := int64(1)
	maxSize := int64(10)
	if pool.Spec.Scaling != nil {
		if pool.Spec.Scaling.MinSize != nil {
			minSize = int64(*pool.Spec.Scaling.MinSize)
		}
		if pool.Spec.Scaling.MaxSize != nil {
			maxSize = int64(*pool.Spec.Scaling.MaxSize)
		}
	}
	// Use the MachinePool replicas as the initial desired count when available.
	if replicas != nil {
		desiredSize = int64(*replicas)
		if desiredSize < minSize {
			desiredSize = minSize
		}
		if desiredSize > maxSize {
			desiredSize = maxSize
		}
	}

	scalingGroup := &cssdk.CreateClusterNodePoolRequestScalingGroup{
		InstanceTypes:      instanceTypes,
		VswitchIds:         vswitchIDs,
		InstanceChargeType: &chargeType,
		ImageType:          &imageType,
		SystemDiskCategory: &systemDiskCategory,
		SystemDiskSize:     &systemDiskSize,
	}
	if pool.Spec.KeyPairName != nil && *pool.Spec.KeyPairName != "" {
		scalingGroup.KeyPair = pool.Spec.KeyPairName
	}

	req := &cssdk.CreateClusterNodePoolRequest{
		Count:        &desiredSize,
		NodepoolInfo: &cssdk.CreateClusterNodePoolRequestNodepoolInfo{Name: &nodepoolName},
		ScalingGroup: scalingGroup,
	}

	nodepoolID, err := s.api.CreateNodePool(clusterID, req)
	if err != nil {
		return errors.Wrap(err, "creating ACK node pool")
	}

	s.scope.Info("ACK node pool creation initiated", "nodepoolID", nodepoolID)
	pool.Status.NodePoolID = nodepoolID
	return nil
}

// DeleteNodePool deletes the ACK node pool associated with the given AliCloudManagedMachinePool.
func (s *Service) DeleteNodePool(_ context.Context, pool *expinfrav1.AliCloudManagedMachinePool) error {
	clusterID := s.scope.ACKClusterID()
	if clusterID == "" {
		s.scope.Info("No ACK cluster ID set, skipping node pool deletion")
		return nil
	}

	nodepoolID := pool.Status.NodePoolID
	if nodepoolID == "" {
		s.scope.Info("No node pool ID in status, skipping deletion", "nodepool", pool.Name)
		return nil
	}

	s.scope.Info("Deleting ACK node pool", "nodepoolID", nodepoolID)

	_, err := s.api.DescribeNodePool(clusterID, nodepoolID)
	if err != nil {
		if isNotFound(err) {
			s.scope.Info("ACK node pool already deleted", "nodepoolID", nodepoolID)
			return nil
		}
		return errors.Wrap(err, "describing node pool before delete")
	}

	deleteReq := &cssdk.DeleteClusterNodepoolRequest{}
	_, err = s.client.DeleteClusterNodepool(&clusterID, &nodepoolID, deleteReq)
	if err != nil {
		if isNotFound(err) {
			return nil
		}
		return errors.Wrap(err, "deleting ACK node pool")
	}

	return nil
}
