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
	"fmt"

	ecssdk "github.com/alibabacloud-go/ecs-20140526/v4/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/pkg/errors"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/tags"
)

// ReconcileBastion ensures that a bastion host exists in a public VSwitch
// with an EIP if the bastion feature is enabled.
func (s *Service) ReconcileBastion() error {
	if !s.scope.Bastion().Enabled {
		s.scope.Info("Bastion host is disabled, skipping reconciliation")
		return s.DeleteBastion()
	}

	s.scope.Info("Reconciling bastion host")

	existing, err := s.describeBastionInstance()
	if err != nil {
		return err
	}
	if existing != nil {
		s.scope.Info("Bastion host already exists", "instance-id", existing.ID)
		s.scope.SetBastionInstance(existing)
		return nil
	}

	publicVSwitches := s.scope.VSwitches().FilterPublic()
	if len(publicVSwitches) == 0 {
		return errors.New("no public VSwitches available for bastion host")
	}

	bastionSpec := s.scope.Bastion()
	clusterName := s.scope.KubernetesClusterName()

	instanceType := bastionSpec.InstanceType
	if instanceType == "" {
		instanceType = infrav1.DefaultBastionInstanceType
	}

	bastionTags := tags.Build(tags.BuildParams{
		ClusterName: clusterName,
		Lifecycle:   infrav1.ResourceLifecycleOwned,
		Name:        tea.String(fmt.Sprintf("%s-bastion", clusterName)),
		Role:        tea.String(infrav1.BastionRoleTagValue),
		Additional:  s.scope.AdditionalTags(),
	})

	sdkTags := make([]*ecssdk.RunInstancesRequestTag, 0, len(bastionTags))
	for k, v := range bastionTags {
		sdkTags = append(sdkTags, &ecssdk.RunInstancesRequestTag{
			Key:   tea.String(k),
			Value: tea.String(v),
		})
	}

	vsw := publicVSwitches[0]

	var sgIDs []*string
	if sg, ok := s.scope.Network().SecurityGroups[infrav1.SecurityGroupBastion]; ok {
		sgIDs = append(sgIDs, tea.String(sg.ID))
	}

	request := &ecssdk.RunInstancesRequest{
		RegionId:                tea.String(s.scope.Region()),
		InstanceType:            tea.String(instanceType),
		VSwitchId:               tea.String(vsw.GetResourceID()),
		Amount:                  tea.Int32(1),
		InstanceName:            tea.String(fmt.Sprintf("%s-bastion", clusterName)),
		HostName:                tea.String("bastion"),
		Tag:                     sdkTags,
		InternetMaxBandwidthOut: tea.Int32(5),
		InternetChargeType:      tea.String("PayByTraffic"),
	}

	if bastionSpec.ImageID != "" {
		request.ImageId = tea.String(bastionSpec.ImageID)
	}

	if s.scope.KeyPairName() != nil {
		request.KeyPairName = s.scope.KeyPairName()
	}

	if len(sgIDs) > 0 {
		request.SecurityGroupId = sgIDs[0]
	}

	response, err := s.client.RunInstances(request)
	if err != nil {
		return errors.Wrap(err, "creating bastion ECS instance")
	}

	if response.Body == nil || response.Body.InstanceIdSets == nil || len(response.Body.InstanceIdSets.InstanceIdSet) == 0 {
		return errors.New("RunInstances returned no instance ID for bastion")
	}

	instanceID := tea.StringValue(response.Body.InstanceIdSets.InstanceIdSet[0])
	s.scope.Info("Created bastion ECS instance", "instance-id", instanceID)

	instance, err := s.InstanceIfExists(&instanceID)
	if err != nil {
		return errors.Wrapf(err, "describing newly created bastion %q", instanceID)
	}
	if instance == nil {
		instance = &infrav1.Instance{
			ID:    instanceID,
			State: infrav1.InstanceStatePending,
			Type:  instanceType,
			Tags:  bastionTags,
		}
	}

	s.scope.SetBastionInstance(instance)
	return nil
}

// DeleteBastion deletes the bastion host instance if it exists.
func (s *Service) DeleteBastion() error {
	instance, err := s.describeBastionInstance()
	if err != nil {
		return err
	}
	if instance == nil {
		s.scope.Info("Bastion host already deleted or not found")
		s.scope.SetBastionInstance(nil)
		return nil
	}

	s.scope.Info("Deleting bastion host", "instance-id", instance.ID)
	if err := s.TerminateInstance(instance.ID); err != nil {
		return errors.Wrapf(err, "deleting bastion host %q", instance.ID)
	}

	s.scope.SetBastionInstance(nil)
	return nil
}

func (s *Service) describeBastionInstance() (*infrav1.Instance, error) {
	clusterName := s.scope.KubernetesClusterName()

	request := &ecssdk.DescribeInstancesRequest{
		RegionId: tea.String(s.scope.Region()),
		Tag: []*ecssdk.DescribeInstancesRequestTag{
			{Key: tea.String(infrav1.ClusterKey(clusterName)), Value: tea.String(string(infrav1.ResourceLifecycleOwned))},
			{Key: tea.String(infrav1.NameAliCloudClusterAPIRole), Value: tea.String(infrav1.BastionRoleTagValue)},
		},
	}

	response, err := s.client.DescribeInstances(request)
	if err != nil {
		return nil, errors.Wrap(err, "describing bastion instances")
	}

	if response.Body == nil || response.Body.Instances == nil || len(response.Body.Instances.Instance) == 0 {
		return nil, nil
	}

	return sdkInstanceToInfra(response.Body.Instances.Instance[0]), nil
}
