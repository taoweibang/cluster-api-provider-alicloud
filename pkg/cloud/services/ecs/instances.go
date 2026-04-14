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
	"context"
	"fmt"

	ecssdk "github.com/alibabacloud-go/ecs-20140526/v4/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/pkg/errors"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/scope"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/tags"
)

// InstanceIfExists returns the instance if it exists, nil otherwise.
func (s *Service) InstanceIfExists(id *string) (*infrav1.Instance, error) {
	if id == nil || *id == "" {
		s.scope.Info("Instance ID is nil, nothing to look up")
		return nil, nil
	}

	s.scope.Info("Looking up ECS instance", "instance-id", *id)

	request := &ecssdk.DescribeInstancesRequest{
		RegionId:    tea.String(s.scope.Region()),
		InstanceIds: tea.String(fmt.Sprintf("[%q]", *id)),
	}

	response, err := s.client.DescribeInstances(request)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, errors.Wrapf(err, "describing instance %q", *id)
	}

	if response.Body == nil || response.Body.Instances == nil || len(response.Body.Instances.Instance) == 0 {
		return nil, nil
	}

	return sdkInstanceToInfra(response.Body.Instances.Instance[0]), nil
}

// TerminateRemainingInstancesInClusterVPC terminates ECS instances in the cluster VPC during cluster delete.
// Skips only when the VPC spec is explicitly tagged shared for this cluster (pre-existing shared VPC).
// If the VPC has no cluster lifecycle tag in spec (common when tags exist only on cloud resources), we still
// sweep so orphan instances do not block VSwitch deletion.
func (s *Service) TerminateRemainingInstancesInClusterVPC() error {
	vpcSpec := s.scope.VPC()
	if vpcSpec.ID == "" {
		s.scope.Info("Skipping VPC instance sweep: no VPC ID")
		return nil
	}
	clusterName := s.scope.KubernetesClusterName()
	if v, ok := vpcSpec.Tags[infrav1.ClusterKey(clusterName)]; ok && infrav1.ResourceLifecycle(v) == infrav1.ResourceLifecycleShared {
		s.scope.Info("Skipping VPC instance sweep: VPC is tagged shared for this cluster", "vpc-id", vpcSpec.ID)
		return nil
	}

	vpcID := vpcSpec.ID
	var nextToken *string
	for {
		request := &ecssdk.DescribeInstancesRequest{
			RegionId:   tea.String(s.scope.Region()),
			VpcId:      tea.String(vpcID),
			MaxResults: tea.Int32(100),
			NextToken:  nextToken,
		}
		response, err := s.client.DescribeInstances(request)
		if err != nil {
			return errors.Wrap(err, "describing instances in cluster VPC for termination sweep")
		}
		if response.Body != nil && response.Body.Instances != nil {
			for _, inst := range response.Body.Instances.Instance {
				id := tea.StringValue(inst.InstanceId)
				if id == "" {
					continue
				}
				s.scope.Info("Terminating ECS instance in managed cluster VPC during delete", "instance-id", id)
				if err := s.TerminateInstance(id); err != nil {
					return err
				}
			}
		}
		if response.Body == nil || response.Body.NextToken == nil || tea.StringValue(response.Body.NextToken) == "" {
			break
		}
		nextToken = response.Body.NextToken
	}
	return nil
}

// TryDeleteUnattachedENIsOnOwnedVSwitches removes ENIs in CAPALI-owned VSwitches that are not attached to
// an ECS instance (e.g. lingering load balancer ENIs). Instance-attached ENIs are left to instance termination.
func (s *Service) TryDeleteUnattachedENIsOnOwnedVSwitches() error {
	for _, vsw := range s.scope.VSwitches() {
		vswID := vsw.GetResourceID()
		if vswID == "" || !vsw.Tags.HasOwned(s.scope.Name()) {
			continue
		}
		if err := s.deleteUnattachedENIsOnVSwitch(vswID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) deleteUnattachedENIsOnVSwitch(vswID string) error {
	var nextToken *string
	for {
		request := &ecssdk.DescribeNetworkInterfacesRequest{
			RegionId:   tea.String(s.scope.Region()),
			VSwitchId:  tea.String(vswID),
			MaxResults: tea.Int32(100),
			NextToken:  nextToken,
		}
		response, err := s.client.DescribeNetworkInterfaces(request)
		if err != nil {
			return errors.Wrapf(err, "describing ENIs on VSwitch %q", vswID)
		}
		if response.Body != nil && response.Body.NetworkInterfaceSets != nil {
			for _, eni := range response.Body.NetworkInterfaceSets.NetworkInterfaceSet {
				eniID := tea.StringValue(eni.NetworkInterfaceId)
				if eniID == "" {
					continue
				}
				if tea.StringValue(eni.InstanceId) != "" {
					continue
				}
				s.scope.Info("Deleting unattached ENI on VSwitch", "eni-id", eniID, "vswitch-id", vswID)
				_, delErr := s.client.DeleteNetworkInterface(&ecssdk.DeleteNetworkInterfaceRequest{
					NetworkInterfaceId: tea.String(eniID),
				})
				if delErr != nil {
					if IsNotFound(delErr) {
						continue
					}
					s.scope.Info("ENI delete skipped or deferred (often service-managed ENI)", "eni-id", eniID, "error", delErr)
				}
			}
		}
		if response.Body == nil || response.Body.NextToken == nil || tea.StringValue(response.Body.NextToken) == "" {
			break
		}
		nextToken = response.Body.NextToken
	}
	return nil
}

// TerminateInstance terminates an ECS instance by ID.
func (s *Service) TerminateInstance(id string) error {
	s.scope.Info("Terminating ECS instance", "instance-id", id)

	request := &ecssdk.DeleteInstanceRequest{
		InstanceId: tea.String(id),
		Force:      tea.Bool(true),
	}

	_, err := s.client.DeleteInstance(request)
	if err != nil {
		if IsNotFound(err) {
			return nil
		}
		return errors.Wrapf(err, "terminating instance %q", id)
	}

	s.scope.Info("Terminated ECS instance", "instance-id", id)
	return nil
}

// CreateInstance creates an ECS instance for the given machine scope.
// It is idempotent: it first checks if an instance matching the machine's tags
// already exists before creating a new one.
func (s *Service) CreateInstance(ctx context.Context, machineScope *scope.MachineScope, userData []byte) (*infrav1.Instance, error) {
	existing, err := s.GetRunningInstanceByTags(machineScope)
	if err != nil {
		return nil, errors.Wrap(err, "checking for existing instance by tags")
	}
	if existing != nil {
		s.scope.Info("Found existing instance by tags, skipping creation", "instance-id", existing.ID)
		return existing, nil
	}

	s.scope.Info("Creating ECS instance", "machine", machineScope.Name())

	spec := machineScope.AliCloudMachine.Spec
	clusterName := s.scope.KubernetesClusterName()

	role := infrav1.CommonRoleTagValue
	if machineScope.IsControlPlane() {
		role = infrav1.APIServerRoleTagValue
	}

	instanceTags := tags.Build(tags.BuildParams{
		ClusterName: clusterName,
		Lifecycle:   infrav1.ResourceLifecycleOwned,
		Name:        tea.String(machineScope.Name()),
		Role:        tea.String(role),
		Additional:  machineScope.AdditionalTags(),
	})

	sdkTags := make([]*ecssdk.RunInstancesRequestTag, 0, len(instanceTags))
	for k, v := range instanceTags {
		sdkTags = append(sdkTags, &ecssdk.RunInstancesRequestTag{
			Key:   tea.String(k),
			Value: tea.String(v),
		})
	}

	request := &ecssdk.RunInstancesRequest{
		RegionId:     tea.String(s.scope.Region()),
		InstanceType: tea.String(spec.InstanceType),
		Amount:       tea.Int32(1),
		Tag:          sdkTags,
	}

	if spec.ImageID != nil && *spec.ImageID != "" {
		request.ImageId = spec.ImageID
	}

	vswID, err := s.resolveVSwitchIDForMachine(machineScope)
	if err != nil {
		return nil, err
	}
	request.VSwitchId = vswID

	if spec.KeyPairName != nil {
		request.KeyPairName = spec.KeyPairName
	} else if s.scope.KeyPairName() != nil {
		request.KeyPairName = s.scope.KeyPairName()
	}

	sgIDs, err := s.resolveSecurityGroupIDsForMachine(machineScope)
	if err != nil {
		return nil, err
	}
	if len(sgIDs) > 0 {
		request.SecurityGroupId = tea.String(sgIDs[0])
		if len(sgIDs) > 1 {
			extra := make([]*string, 0, len(sgIDs)-1)
			for _, sg := range sgIDs[1:] {
				extra = append(extra, tea.String(sg))
			}
			request.SecurityGroupIds = extra
		}
	}

	// ECS rejects RunInstances when system disk category is missing/unsupported for the instance type/region.
	// Default to ESSD (CAPA-style implicit root volume) when the machine spec omits disk or category.
	if spec.SystemDisk != nil && spec.SystemDisk.Category != "" {
		size := spec.SystemDisk.Size
		if size <= 0 {
			size = 120
		}
		request.SystemDisk = &ecssdk.RunInstancesRequestSystemDisk{
			Size:     tea.String(fmt.Sprintf("%d", size)),
			Category: tea.String(string(spec.SystemDisk.Category)),
		}
		if spec.SystemDisk.PerformanceLevel != nil {
			request.SystemDisk.PerformanceLevel = spec.SystemDisk.PerformanceLevel
		}
	} else {
		size := int64(120)
		if spec.SystemDisk != nil && spec.SystemDisk.Size > 0 {
			size = spec.SystemDisk.Size
		}
		request.SystemDisk = &ecssdk.RunInstancesRequestSystemDisk{
			Size:             tea.String(fmt.Sprintf("%d", size)),
			Category:         tea.String(string(infrav1.DiskCategoryCloudESSD)),
			PerformanceLevel: tea.String("PL0"),
		}
	}

	if len(spec.DataDisks) > 0 {
		dataDisks := make([]*ecssdk.RunInstancesRequestDataDisk, 0, len(spec.DataDisks))
		for i := range spec.DataDisks {
			dd := &ecssdk.RunInstancesRequestDataDisk{
				Size:     tea.Int32(int32(spec.DataDisks[i].Size)),
				Category: tea.String(string(spec.DataDisks[i].Category)),
			}
			if spec.DataDisks[i].PerformanceLevel != nil {
				dd.PerformanceLevel = spec.DataDisks[i].PerformanceLevel
			}
			if spec.DataDisks[i].Encrypted != nil {
				dd.Encrypted = tea.String(fmt.Sprintf("%t", *spec.DataDisks[i].Encrypted))
			}
			dataDisks = append(dataDisks, dd)
		}
		request.DataDisk = dataDisks
	}

	if spec.RAMRoleName != "" {
		request.RamRoleName = tea.String(spec.RAMRoleName)
	}

	if spec.SpotStrategy != nil {
		request.SpotStrategy = spec.SpotStrategy
	}

	if spec.InternetAccessible != nil {
		if spec.InternetAccessible.InternetMaxBandwidthOut != nil {
			request.InternetMaxBandwidthOut = tea.Int32(int32(*spec.InternetAccessible.InternetMaxBandwidthOut))
		}
		if spec.InternetAccessible.InternetChargeType != nil {
			request.InternetChargeType = spec.InternetAccessible.InternetChargeType
		}
	}

	if len(userData) > 0 {
		// ECS applies UserData only on the first OS boot of a new instance. Replacing a Machine without
		// deleting the cloud instance (e.g. tag-matched reuse) would skip bootstrap; see GetRunningInstanceByTags + CreateInstance.
		// Alibaba Cloud limits UserData to 32 KiB before Base64; kubeadm bootstrap cloud-config often exceeds that — gzip when needed
		// (cloud-init decompresses gzip user-data automatically). See encodeUserDataForECS.
		encoded, encErr := encodeUserDataForECS(userData, spec.UncompressedUserData)
		if encErr != nil {
			return nil, errors.Wrap(encErr, "encoding ECS user data")
		}
		request.UserData = tea.String(encoded)
		s.scope.Info("Prepared ECS UserData", "raw-bytes", len(userData), "base64-chars", len(encoded))
	}

	request.InstanceName = tea.String(machineScope.Name())
	request.HostName = tea.String(machineScope.Name())

	response, err := s.client.RunInstances(request)
	if err != nil {
		return nil, errors.Wrap(err, "running ECS instance")
	}

	if response.Body == nil || response.Body.InstanceIdSets == nil || len(response.Body.InstanceIdSets.InstanceIdSet) == 0 {
		return nil, errors.New("RunInstances returned no instance IDs")
	}

	instanceID := tea.StringValue(response.Body.InstanceIdSets.InstanceIdSet[0])
	s.scope.Info("Created ECS instance", "instance-id", instanceID)

	instance, err := s.InstanceIfExists(&instanceID)
	if err != nil {
		return nil, errors.Wrapf(err, "describing newly created instance %q", instanceID)
	}
	if instance == nil {
		return &infrav1.Instance{
			ID:    instanceID,
			State: infrav1.InstanceStatePending,
			Type:  spec.InstanceType,
			Tags:  instanceTags,
		}, nil
	}

	return instance, nil
}

// GetRunningInstanceByTags finds a running instance matching the machine's cluster and name tags.
func (s *Service) GetRunningInstanceByTags(machineScope *scope.MachineScope) (*infrav1.Instance, error) {
	clusterName := s.scope.KubernetesClusterName()

	request := &ecssdk.DescribeInstancesRequest{
		RegionId: tea.String(s.scope.Region()),
		Tag: []*ecssdk.DescribeInstancesRequestTag{
			{Key: tea.String(infrav1.ClusterKey(clusterName)), Value: tea.String(string(infrav1.ResourceLifecycleOwned))},
			{Key: tea.String("Name"), Value: tea.String(machineScope.Name())},
		},
		Status: tea.String("Running"),
	}

	response, err := s.client.DescribeInstances(request)
	if err != nil {
		return nil, errors.Wrap(err, "describing instances by tags")
	}

	if response.Body == nil || response.Body.Instances == nil || len(response.Body.Instances.Instance) == 0 {
		return nil, nil
	}

	return sdkInstanceToInfra(response.Body.Instances.Instance[0]), nil
}

// resolveVSwitchIDForMachine returns the VSwitch for RunInstances: explicit machine spec, else a private
// cluster VSwitch (matching Machine.spec.failureDomain when set), matching CAPA-style subnet resolution.
func (s *Service) resolveVSwitchIDForMachine(machineScope *scope.MachineScope) (*string, error) {
	spec := machineScope.AliCloudMachine.Spec
	if spec.VSwitchID != nil && *spec.VSwitchID != "" {
		return spec.VSwitchID, nil
	}
	private := s.scope.VSwitches().FilterPrivate()
	if len(private) == 0 {
		return nil, errors.New("no private VSwitches in cluster network; set spec.vswitchID or ensure the cluster has private VSwitches")
	}
	fd := machineScope.Machine.Spec.FailureDomain
	if fd != "" {
		zoned := private.FilterByZone(fd)
		if len(zoned) > 0 {
			return tea.String(zoned[0].GetResourceID()), nil
		}
	}
	return tea.String(private[0].GetResourceID()), nil
}

// resolveSecurityGroupIDsForMachine returns security groups for RunInstances: explicit machine spec, else
// the control-plane or node SG from cluster status (aligned with CAPA GetCoreSecurityGroups).
func (s *Service) resolveSecurityGroupIDsForMachine(machineScope *scope.MachineScope) ([]string, error) {
	spec := machineScope.AliCloudMachine.Spec
	if len(spec.SecurityGroupIDs) > 0 {
		return spec.SecurityGroupIDs, nil
	}
	role := infrav1.SecurityGroupNode
	if machineScope.IsControlPlane() {
		role = infrav1.SecurityGroupControlPlane
	}
	net := s.scope.Network()
	if net.SecurityGroups == nil {
		return nil, errors.New("cluster security groups are not ready yet (status.network.securityGroups is empty)")
	}
	sg, ok := net.SecurityGroups[role]
	if !ok || sg.ID == "" {
		return nil, errors.Errorf("no security group for role %q in cluster status yet", role)
	}
	return []string{sg.ID}, nil
}

func sdkInstanceToInfra(inst *ecssdk.DescribeInstancesResponseBodyInstancesInstance) *infrav1.Instance {
	instance := &infrav1.Instance{
		ID:               tea.StringValue(inst.InstanceId),
		State:            infrav1.InstanceState(tea.StringValue(inst.Status)),
		Type:             tea.StringValue(inst.InstanceType),
		ImageID:          tea.StringValue(inst.ImageId),
		AvailabilityZone: tea.StringValue(inst.ZoneId),
		HostName:         tea.StringValue(inst.HostName),
	}

	if inst.KeyPairName != nil {
		instance.KeyPairName = inst.KeyPairName
	}

	if inst.VpcAttributes != nil {
		instance.VSwitchID = tea.StringValue(inst.VpcAttributes.VSwitchId)
		if inst.VpcAttributes.PrivateIpAddress != nil && len(inst.VpcAttributes.PrivateIpAddress.IpAddress) > 0 {
			instance.PrivateIP = inst.VpcAttributes.PrivateIpAddress.IpAddress[0]
		}
	}

	if inst.SecurityGroupIds != nil {
		for _, sgID := range inst.SecurityGroupIds.SecurityGroupId {
			instance.SecurityGroupIDs = append(instance.SecurityGroupIDs, tea.StringValue(sgID))
		}
	}

	if inst.Tags != nil {
		instance.Tags = make(map[string]string)
		for _, tag := range inst.Tags.Tag {
			instance.Tags[tea.StringValue(tag.TagKey)] = tea.StringValue(tag.TagValue)
		}
	}

	return instance
}
