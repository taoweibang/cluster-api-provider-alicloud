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

package vpc

import (
	"github.com/alibabacloud-go/tea/tea"
	vpcsdk "github.com/alibabacloud-go/vpc-20160428/v7/client"
	"github.com/pkg/errors"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/tags"
)

// ReconcileVPC ensures the VPC exists and is correctly configured.
func (s *Service) ReconcileVPC() error {
	s.scope.Info("Reconciling VPC")

	vpcSpec := s.scope.VPC()

	if vpcSpec.ID != "" {
		existing, err := s.describeVPC(vpcSpec.ID)
		if err != nil {
			return err
		}
		if existing != nil {
			s.scope.Info("VPC already exists", "vpc-id", vpcSpec.ID)
			// Populate CIDRBlock from cloud if missing — needed by downstream services
			// (e.g. security group self-referencing rules) that require the VPC CIDR.
			if vpcSpec.CIDRBlock == "" && existing.CidrBlock != nil {
				vpcSpec.CIDRBlock = tea.StringValue(existing.CidrBlock)
			}
			// For BYO (unmanaged) VPCs, only apply the cloud-provider cluster tag
			// with value "shared" — never "owned". CAPA convention: absence of CAPALI
			// ownership tags is what marks a VPC as unmanaged; writing "owned" here
			// would make DeleteVPC attempt to delete a VPC it did not create.
			if vpcSpec.IsUnmanaged(s.scope.Name()) {
				return s.ensureVPCCloudProviderTag(vpcSpec.ID)
			}
			return s.ensureVPCTags(vpcSpec.ID)
		}
	}

	if vpcSpec.IsUnmanaged(s.scope.Name()) {
		return errors.Errorf("unmanaged VPC %q not found", vpcSpec.ID)
	}

	s.scope.Info("Creating VPC")

	cidrBlock := vpcSpec.CIDRBlock
	if cidrBlock == "" {
		cidrBlock = "10.0.0.0/16"
	}

	clusterName := s.scope.KubernetesClusterName()
	vpcName := clusterName + "-vpc"

	request := &vpcsdk.CreateVpcRequest{
		RegionId:  tea.String(s.scope.Region()),
		CidrBlock: tea.String(cidrBlock),
		VpcName:   tea.String(vpcName),
	}

	response, err := s.client.CreateVpc(request)
	if err != nil {
		return errors.Wrap(err, "creating VPC")
	}

	vpcID := tea.StringValue(response.Body.VpcId)
	s.scope.Info("Created VPC", "vpc-id", vpcID)

	vpcSpec.ID = vpcID
	if response.Body.VRouterId != nil {
		vpcSpec.VRouterID = response.Body.VRouterId
	}

	if err := s.tagVPCResources(vpcID, clusterName); err != nil {
		return errors.Wrapf(err, "tagging VPC %q", vpcID)
	}

	return nil
}

// DeleteVPC deletes the managed VPC.
func (s *Service) DeleteVPC() error {
	vpcSpec := s.scope.VPC()
	if vpcSpec.ID == "" {
		s.scope.Info("No VPC to delete")
		return nil
	}

	if vpcSpec.IsUnmanaged(s.scope.Name()) {
		s.scope.Info("Skipping deletion of unmanaged VPC", "vpc-id", vpcSpec.ID)
		return nil
	}

	s.scope.Info("Deleting VPC", "vpc-id", vpcSpec.ID)

	request := &vpcsdk.DeleteVpcRequest{
		VpcId: tea.String(vpcSpec.ID),
	}

	_, err := s.client.DeleteVpc(request)
	if err != nil {
		if IsNotFound(err) {
			return nil
		}
		return errors.Wrapf(err, "deleting VPC %q", vpcSpec.ID)
	}

	s.scope.Info("Deleted VPC", "vpc-id", vpcSpec.ID)
	return nil
}

func (s *Service) describeVPC(vpcID string) (*vpcsdk.DescribeVpcsResponseBodyVpcsVpc, error) {
	request := &vpcsdk.DescribeVpcsRequest{
		RegionId: tea.String(s.scope.Region()),
		VpcId:    tea.String(vpcID),
	}

	response, err := s.client.DescribeVpcs(request)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, errors.Wrapf(err, "describing VPC %q", vpcID)
	}

	if response.Body == nil || response.Body.Vpcs == nil || len(response.Body.Vpcs.Vpc) == 0 {
		return nil, nil
	}

	return response.Body.Vpcs.Vpc[0], nil
}

func (s *Service) ensureVPCTags(vpcID string) error {
	clusterName := s.scope.KubernetesClusterName()

	desired := tags.Build(tags.BuildParams{
		ClusterName: clusterName,
		Lifecycle:   infrav1.ResourceLifecycleOwned,
		Additional:  s.scope.AdditionalTags(),
	})

	existing := s.scope.VPC().Tags
	toApply := tags.EnsureTags(existing, desired)
	if len(toApply) == 0 {
		return nil
	}

	return s.tagVPCResources(vpcID, clusterName)
}

// ensureVPCCloudProviderTag applies only the kubernetes.io/cluster/<name>=shared tag to a BYO
// (unmanaged) VPC. This is required by the AliCloud cloud-controller-manager (CCM) so that
// Services of type LoadBalancer can discover the correct VPC. Following CAPA convention, BYO
// VPCs must never receive "owned" lifecycle tags — that would cause DeleteVPC to attempt deletion
// of infrastructure it did not create.
func (s *Service) ensureVPCCloudProviderTag(vpcID string) error {
	clusterName := s.scope.KubernetesClusterName()
	clusterTagKey := infrav1.ClusterKey(clusterName)

	// Skip if the cluster tag is already present (owned or shared).
	if existing := s.scope.VPC().Tags; existing[clusterTagKey] != "" {
		return nil
	}

	sdkTags := []*vpcsdk.TagResourcesRequestTag{
		{
			Key:   tea.String(clusterTagKey),
			Value: tea.String(string(infrav1.ResourceLifecycleShared)),
		},
	}

	request := &vpcsdk.TagResourcesRequest{
		RegionId:     tea.String(s.scope.Region()),
		ResourceType: tea.String("VPC"),
		ResourceId:   []*string{tea.String(vpcID)},
		Tag:          sdkTags,
	}

	if _, err := s.client.TagResources(request); err != nil {
		return errors.Wrapf(err, "tagging BYO VPC %q with cloud-provider cluster tag", vpcID)
	}

	// Record in memory so IsUnmanaged() keeps returning true (Tags still has no "owned" entry).
	if s.scope.VPC().Tags == nil {
		s.scope.VPC().Tags = make(infrav1.Tags)
	}
	s.scope.VPC().Tags[clusterTagKey] = string(infrav1.ResourceLifecycleShared)
	return nil
}

func (s *Service) tagVPCResources(vpcID, clusterName string) error {
	desired := tags.Build(tags.BuildParams{
		ClusterName: clusterName,
		Lifecycle:   infrav1.ResourceLifecycleOwned,
		Additional:  s.scope.AdditionalTags(),
	})

	sdkTags := make([]*vpcsdk.TagResourcesRequestTag, 0, len(desired))
	for k, v := range desired {
		sdkTags = append(sdkTags, &vpcsdk.TagResourcesRequestTag{
			Key:   tea.String(k),
			Value: tea.String(v),
		})
	}

	request := &vpcsdk.TagResourcesRequest{
		RegionId:     tea.String(s.scope.Region()),
		ResourceType: tea.String("VPC"),
		ResourceId:   []*string{tea.String(vpcID)},
		Tag:          sdkTags,
	}

	_, err := s.client.TagResources(request)
	if err != nil {
		return errors.Wrapf(err, "tagging VPC %q", vpcID)
	}

	s.scope.VPC().Tags = desired
	return nil
}
