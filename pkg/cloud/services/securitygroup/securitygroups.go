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

package securitygroup

import (
	"fmt"
	"strings"

	ecssdk "github.com/alibabacloud-go/ecs-20140526/v4/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/pkg/errors"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/tags"
)

const sdkErrAuthorizationDuplicate = "AuthorizationDuplicate"

var requiredRoles = []infrav1.SecurityGroupRole{
	infrav1.SecurityGroupAPIServerLB,
	infrav1.SecurityGroupLB,
	infrav1.SecurityGroupControlPlane,
	infrav1.SecurityGroupNode,
	infrav1.SecurityGroupBastion,
}

// securityGroupDeleteOrder prefers bastion last (SSH ingress on control plane/node uses bastion as
// source). Control plane and node still cross-reference each other as SourceGroupId; delete order
// alone is insufficient — revokeCrossReferencesBeforeDelete strips those rules before DeleteSecurityGroup.
var securityGroupDeleteOrder = []infrav1.SecurityGroupRole{
	infrav1.SecurityGroupControlPlane,
	infrav1.SecurityGroupNode,
	infrav1.SecurityGroupLB,
	infrav1.SecurityGroupAPIServerLB,
	infrav1.SecurityGroupBastion,
}

// ReconcileSecurityGroups ensures all required security groups exist.
func (s *Service) ReconcileSecurityGroups() error {
	s.scope.Info("Reconciling security groups")

	if s.scope.Network().SecurityGroups == nil {
		s.scope.Network().SecurityGroups = make(map[infrav1.SecurityGroupRole]infrav1.SecurityGroup)
	}

	overrides := s.scope.SecurityGroupOverrides()

	for _, role := range requiredRoles {
		if overrideID, ok := overrides[role]; ok && overrideID != "" {
			s.scope.Info("Using security group override", "role", role, "sg-id", overrideID)
			s.scope.Network().SecurityGroups[role] = infrav1.SecurityGroup{
				ID:   overrideID,
				Name: fmt.Sprintf("%s-%s-override", s.scope.KubernetesClusterName(), role),
			}
			continue
		}

		existing, ok := s.scope.Network().SecurityGroups[role]
		if ok && existing.ID != "" {
			found, err := s.describeSecurityGroup(existing.ID)
			if err != nil {
				return err
			}
			if found {
				s.scope.Info("Security group already exists", "role", role, "sg-id", existing.ID)
				if err := s.reconcileIngressRules(role, existing.ID); err != nil {
					return errors.Wrapf(err, "reconciling ingress rules for role %q", role)
				}
				continue
			}
		}

		sg, err := s.createSecurityGroup(role)
		if err != nil {
			return errors.Wrapf(err, "creating security group for role %q", role)
		}

		s.scope.Network().SecurityGroups[role] = *sg

		if err := s.reconcileIngressRules(role, sg.ID); err != nil {
			return errors.Wrapf(err, "reconciling ingress rules for role %q", role)
		}
	}

	return nil
}

// DeleteSecurityGroups deletes all managed security groups.
func (s *Service) DeleteSecurityGroups() error {
	s.scope.Info("Deleting security groups")

	if s.scope.Network().SecurityGroups == nil {
		return nil
	}

	overrides := s.scope.SecurityGroupOverrides()
	clusterName := s.scope.KubernetesClusterName()
	namePrefix := clusterName + "-"

	deleteRole := func(role infrav1.SecurityGroupRole, sg infrav1.SecurityGroup) error {
		if sg.ID == "" {
			return nil
		}
		if overrideID, ok := overrides[role]; ok && overrideID != "" {
			s.scope.Info("Skipping security group override (not managed by CAPALI)", "role", role, "sg-id", sg.ID)
			return nil
		}
		owned := sg.Tags.HasOwned(s.scope.Name())
		nameMatch := sg.Name != "" && strings.HasPrefix(sg.Name, namePrefix)
		if !owned && !nameMatch {
			s.scope.Info("Skipping unmanaged security group", "role", role, "sg-id", sg.ID)
			return nil
		}

		s.scope.Info("Deleting security group", "role", role, "sg-id", sg.ID)

		if err := s.revokeCrossReferencesBeforeDelete(sg.ID); err != nil {
			return errors.Wrapf(err, "revoking cross-references before deleting security group %q", sg.ID)
		}

		request := &ecssdk.DeleteSecurityGroupRequest{
			RegionId:        tea.String(s.scope.Region()),
			SecurityGroupId: tea.String(sg.ID),
		}

		_, err := s.client.DeleteSecurityGroup(request)
		if err != nil {
			if IsNotFound(err) {
				return nil
			}
			return errors.Wrapf(err, "deleting security group %q (role=%s)", sg.ID, role)
		}

		s.scope.Info("Deleted security group", "role", role, "sg-id", sg.ID)
		return nil
	}

	for _, role := range securityGroupDeleteOrder {
		sg, ok := s.scope.Network().SecurityGroups[role]
		if !ok {
			continue
		}
		if err := deleteRole(role, sg); err != nil {
			return err
		}
	}

	for role, sg := range s.scope.Network().SecurityGroups {
		deletedInOrder := false
		for _, r := range securityGroupDeleteOrder {
			if r == role {
				deletedInOrder = true
				break
			}
		}
		if deletedInOrder {
			continue
		}
		if err := deleteRole(role, sg); err != nil {
			return err
		}
	}

	if err := s.deleteRemainingClusterSecurityGroupsInVPC(); err != nil {
		return err
	}

	s.scope.Network().SecurityGroups = nil
	return nil
}

// deleteRemainingClusterSecurityGroupsInVPC lists security groups in the cluster VPC and deletes any
// still present after the status map pass: owned-tagged resources and CAPALI-named groups (clusterName-role).
// CLB can create VPC security groups that are never recorded on AliCloudCluster status; waiting for SLB
// removal plus this sweep avoids DependencyViolation.SecurityGroup on VPC delete.
func (s *Service) deleteRemainingClusterSecurityGroupsInVPC() error {
	vpcID := s.scope.VPC().ID
	if vpcID == "" {
		return nil
	}
	if s.scope.VPC().IsUnmanaged(s.scope.Name()) {
		return nil
	}

	clusterName := s.scope.KubernetesClusterName()
	namePrefix := clusterName + "-"

	var nextToken *string
	for {
		request := &ecssdk.DescribeSecurityGroupsRequest{
			RegionId:   tea.String(s.scope.Region()),
			VpcId:      tea.String(vpcID),
			MaxResults: tea.Int32(100),
		}
		if nextToken != nil {
			request.NextToken = nextToken
		}

		response, err := s.client.DescribeSecurityGroups(request)
		if err != nil {
			return errors.Wrapf(err, "listing security groups in VPC %q for deletion sweep", vpcID)
		}
		if response.Body == nil || response.Body.SecurityGroups == nil {
			break
		}

		for _, sg := range response.Body.SecurityGroups.SecurityGroup {
			if sg == nil {
				continue
			}
			sgID := tea.StringValue(sg.SecurityGroupId)
			if sgID == "" {
				continue
			}
			tagMap := securityGroupTagsFromDescribe(sg.Tags)
			sgName := tea.StringValue(sg.SecurityGroupName)
			owned := tagMap.HasOwned(clusterName)
			named := sgName != "" && strings.HasPrefix(sgName, namePrefix)
			if !owned && !named {
				continue
			}

			s.scope.Info("Deleting security group (VPC sweep)", "sg-id", sgID, "name", sgName, "ownedTag", owned, "namePrefixMatch", named)

			if err := s.revokeCrossReferencesBeforeDelete(sgID); err != nil {
				return errors.Wrapf(err, "revoking cross-references before VPC sweep delete of %q", sgID)
			}

			_, delErr := s.client.DeleteSecurityGroup(&ecssdk.DeleteSecurityGroupRequest{
				RegionId:        tea.String(s.scope.Region()),
				SecurityGroupId: tea.String(sgID),
			})
			if delErr != nil {
				if IsNotFound(delErr) {
					continue
				}
				return errors.Wrapf(delErr, "deleting security group %q from VPC sweep", sgID)
			}
			s.scope.Info("Deleted security group (VPC sweep)", "sg-id", sgID)
		}

		if response.Body.NextToken == nil || tea.StringValue(response.Body.NextToken) == "" {
			break
		}
		nextToken = response.Body.NextToken
	}

	return nil
}

func securityGroupTagsFromDescribe(tags *ecssdk.DescribeSecurityGroupsResponseBodySecurityGroupsSecurityGroupTags) infrav1.Tags {
	if tags == nil || len(tags.Tag) == 0 {
		return nil
	}
	out := make(infrav1.Tags)
	for _, t := range tags.Tag {
		if t == nil {
			continue
		}
		out[tea.StringValue(t.TagKey)] = tea.StringValue(t.TagValue)
	}
	return out
}

func (s *Service) createSecurityGroup(role infrav1.SecurityGroupRole) (*infrav1.SecurityGroup, error) {
	clusterName := s.scope.KubernetesClusterName()
	sgName := fmt.Sprintf("%s-%s", clusterName, role)

	if adopted, err := s.findExistingSecurityGroupByName(sgName); err != nil {
		return nil, err
	} else if adopted != nil {
		s.scope.Info("Adopting existing security group (avoid duplicate after failed patch or API race)", "role", role, "sg-id", adopted.ID, "name", sgName)
		return adopted, nil
	}

	s.scope.Info("Creating security group", "role", role, "name", sgName)

	sgTags := tags.Build(tags.BuildParams{
		ClusterName: clusterName,
		Lifecycle:   infrav1.ResourceLifecycleOwned,
		Name:        tea.String(sgName),
		Role:        tea.String(string(role)),
		Additional:  s.scope.AdditionalTags(),
	})

	sdkTags := make([]*ecssdk.CreateSecurityGroupRequestTag, 0, len(sgTags))
	for k, v := range sgTags {
		sdkTags = append(sdkTags, &ecssdk.CreateSecurityGroupRequestTag{
			Key:   tea.String(k),
			Value: tea.String(v),
		})
	}

	request := &ecssdk.CreateSecurityGroupRequest{
		RegionId:          tea.String(s.scope.Region()),
		VpcId:             tea.String(s.scope.VPC().ID),
		SecurityGroupName: tea.String(sgName),
		SecurityGroupType: tea.String("normal"),
		Description:       tea.String(fmt.Sprintf("CAPALI managed security group for %s role %s", clusterName, role)),
		Tag:               sdkTags,
	}

	response, err := s.client.CreateSecurityGroup(request)
	if err != nil {
		return nil, errors.Wrap(err, "creating security group")
	}

	sgID := tea.StringValue(response.Body.SecurityGroupId)
	s.scope.Info("Created security group", "role", role, "sg-id", sgID)

	return &infrav1.SecurityGroup{
		ID:   sgID,
		Name: sgName,
		Tags: sgTags,
	}, nil
}

// findExistingSecurityGroupByName lists the cluster VPC and returns a group whose SecurityGroupName matches.
// CAPALI uses a deterministic name per cluster and role; this dedupes after partial reconciles or API races.
func (s *Service) findExistingSecurityGroupByName(sgName string) (*infrav1.SecurityGroup, error) {
	vpcID := s.scope.VPC().ID
	if vpcID == "" {
		return nil, nil
	}
	clusterName := s.scope.KubernetesClusterName()

	var nextToken *string
	for {
		request := &ecssdk.DescribeSecurityGroupsRequest{
			RegionId:   tea.String(s.scope.Region()),
			VpcId:      tea.String(vpcID),
			MaxResults: tea.Int32(100),
		}
		if nextToken != nil {
			request.NextToken = nextToken
		}

		response, err := s.client.DescribeSecurityGroups(request)
		if err != nil {
			return nil, errors.Wrap(err, "listing security groups for adoption")
		}
		if response.Body == nil || response.Body.SecurityGroups == nil {
			break
		}

		for _, sg := range response.Body.SecurityGroups.SecurityGroup {
			if sg == nil {
				continue
			}
			if tea.StringValue(sg.SecurityGroupName) != sgName {
				continue
			}
			sgID := tea.StringValue(sg.SecurityGroupId)
			if sgID == "" {
				continue
			}
			tagMap := securityGroupTagsFromDescribe(sg.Tags)
			if len(tagMap) > 0 && !tagMap.HasOwned(clusterName) {
				continue
			}
			return &infrav1.SecurityGroup{
				ID:   sgID,
				Name: sgName,
				Tags: tagMap,
			}, nil
		}

		if response.Body.NextToken == nil || tea.StringValue(response.Body.NextToken) == "" {
			break
		}
		nextToken = response.Body.NextToken
	}

	return nil, nil
}

func (s *Service) reconcileIngressRules(role infrav1.SecurityGroupRole, sgID string) error {
	rules := s.defaultIngressRulesForRole(role)

	for _, rule := range rules {
		if err := s.authorizeSecurityGroup(sgID, rule); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) defaultIngressRulesForRole(role infrav1.SecurityGroupRole) []infrav1.IngressRule {
	switch role {
	case infrav1.SecurityGroupAPIServerLB:
		return []infrav1.IngressRule{
			{
				Description: "Kubernetes API",
				Protocol:    infrav1.SecurityGroupProtocolTCP,
				FromPort:    int64(infrav1.DefaultAPIServerPort),
				ToPort:      int64(infrav1.DefaultAPIServerPort),
				CidrBlocks:  []string{"0.0.0.0/0"},
			},
		}
	case infrav1.SecurityGroupControlPlane:
		return []infrav1.IngressRule{
			{
				Description: "Kubernetes API",
				Protocol:    infrav1.SecurityGroupProtocolTCP,
				FromPort:    int64(infrav1.DefaultAPIServerPort),
				ToPort:      int64(infrav1.DefaultAPIServerPort),
				SourceSecurityGroupRoles: []infrav1.SecurityGroupRole{
					infrav1.SecurityGroupAPIServerLB,
					infrav1.SecurityGroupControlPlane,
					infrav1.SecurityGroupNode,
				},
			},
			{
				Description:              "etcd peer",
				Protocol:                 infrav1.SecurityGroupProtocolTCP,
				FromPort:                 2380,
				ToPort:                   2380,
				SourceSecurityGroupRoles: []infrav1.SecurityGroupRole{infrav1.SecurityGroupControlPlane},
			},
			{
				Description:              "etcd client",
				Protocol:                 infrav1.SecurityGroupProtocolTCP,
				FromPort:                 2379,
				ToPort:                   2379,
				SourceSecurityGroupRoles: []infrav1.SecurityGroupRole{infrav1.SecurityGroupControlPlane},
			},
			{
				Description:              "SSH",
				Protocol:                 infrav1.SecurityGroupProtocolTCP,
				FromPort:                 22,
				ToPort:                   22,
				SourceSecurityGroupRoles: []infrav1.SecurityGroupRole{infrav1.SecurityGroupBastion},
			},
			{
				Description: "Kubelet API",
				Protocol:    infrav1.SecurityGroupProtocolTCP,
				FromPort:    10250,
				ToPort:      10250,
				SourceSecurityGroupRoles: []infrav1.SecurityGroupRole{
					infrav1.SecurityGroupControlPlane,
					infrav1.SecurityGroupNode,
				},
			},
			{
				Description:              "Node to control plane all traffic",
				Protocol:                 infrav1.SecurityGroupProtocolAll,
				FromPort:                 -1,
				ToPort:                   -1,
				SourceSecurityGroupRoles: []infrav1.SecurityGroupRole{infrav1.SecurityGroupNode},
			},
		}
	case infrav1.SecurityGroupNode:
		return []infrav1.IngressRule{
			{
				Description:              "Node to node all traffic",
				Protocol:                 infrav1.SecurityGroupProtocolAll,
				FromPort:                 -1,
				ToPort:                   -1,
				SourceSecurityGroupRoles: []infrav1.SecurityGroupRole{infrav1.SecurityGroupNode},
			},
			{
				Description:              "Control plane to node all traffic",
				Protocol:                 infrav1.SecurityGroupProtocolAll,
				FromPort:                 -1,
				ToPort:                   -1,
				SourceSecurityGroupRoles: []infrav1.SecurityGroupRole{infrav1.SecurityGroupControlPlane},
			},
			{
				Description:              "SSH",
				Protocol:                 infrav1.SecurityGroupProtocolTCP,
				FromPort:                 22,
				ToPort:                   22,
				SourceSecurityGroupRoles: []infrav1.SecurityGroupRole{infrav1.SecurityGroupBastion},
			},
		}
	case infrav1.SecurityGroupBastion:
		return []infrav1.IngressRule{
			{
				Description: "SSH",
				Protocol:    infrav1.SecurityGroupProtocolTCP,
				FromPort:    22,
				ToPort:      22,
				CidrBlocks:  []string{"0.0.0.0/0"},
			},
		}
	case infrav1.SecurityGroupLB:
		return []infrav1.IngressRule{
			{
				Description: "Kubernetes API from LB",
				Protocol:    infrav1.SecurityGroupProtocolTCP,
				FromPort:    int64(infrav1.DefaultAPIServerPort),
				ToPort:      int64(infrav1.DefaultAPIServerPort),
				CidrBlocks:  []string{"0.0.0.0/0"},
			},
		}
	}
	return nil
}

func (s *Service) authorizeSecurityGroup(sgID string, rule infrav1.IngressRule) error {
	portRange := fmt.Sprintf("%d/%d", rule.FromPort, rule.ToPort)
	if rule.Protocol == infrav1.SecurityGroupProtocolAll {
		portRange = "-1/-1"
	}

	for _, cidr := range rule.CidrBlocks {
		request := &ecssdk.AuthorizeSecurityGroupRequest{
			RegionId:        tea.String(s.scope.Region()),
			SecurityGroupId: tea.String(sgID),
			IpProtocol:      tea.String(string(rule.Protocol)),
			PortRange:       tea.String(portRange),
			SourceCidrIp:    tea.String(cidr),
			Description:     tea.String(rule.Description),
			Policy:          tea.String("accept"),
		}

		_, err := s.client.AuthorizeSecurityGroup(request)
		if err != nil {
			if sdkErrorCode(err) == sdkErrAuthorizationDuplicate {
				continue
			}
			return errors.Wrapf(err, "authorizing ingress rule %q for SG %q", rule.Description, sgID)
		}
	}

	for _, sourceRole := range rule.SourceSecurityGroupRoles {
		sourceSG, ok := s.scope.Network().SecurityGroups[sourceRole]
		if !ok || sourceSG.ID == "" {
			continue
		}

		// Alibaba Cloud rejects AuthorizeSecurityGroup when SourceGroupId equals SecurityGroupId
		// (InvalidParameter.Conflict). Use the VPC IPv4 CIDR as the source for that case.
		if sourceSG.ID == sgID {
			vpcCidr := strings.TrimSpace(s.scope.VPC().CIDRBlock)
			if vpcCidr == "" {
				return errors.Errorf(
					"VPC CIDR is required to authorize self-referenced ingress rule %q on SG %q (AliCloud forbids SourceGroupId == SecurityGroupId)",
					rule.Description, sgID,
				)
			}
			request := &ecssdk.AuthorizeSecurityGroupRequest{
				RegionId:        tea.String(s.scope.Region()),
				SecurityGroupId: tea.String(sgID),
				IpProtocol:      tea.String(string(rule.Protocol)),
				PortRange:       tea.String(portRange),
				SourceCidrIp:    tea.String(vpcCidr),
				Description:     tea.String(rule.Description),
				Policy:          tea.String("accept"),
			}
			_, err := s.client.AuthorizeSecurityGroup(request)
			if err != nil {
				if sdkErrorCode(err) == sdkErrAuthorizationDuplicate {
					continue
				}
				return errors.Wrapf(err, "authorizing ingress rule %q for SG %q (VPC CIDR source, self-role %s)", rule.Description, sgID, sourceRole)
			}
			continue
		}

		request := &ecssdk.AuthorizeSecurityGroupRequest{
			RegionId:        tea.String(s.scope.Region()),
			SecurityGroupId: tea.String(sgID),
			IpProtocol:      tea.String(string(rule.Protocol)),
			PortRange:       tea.String(portRange),
			SourceGroupId:   tea.String(sourceSG.ID),
			Description:     tea.String(rule.Description),
			Policy:          tea.String("accept"),
		}

		_, err := s.client.AuthorizeSecurityGroup(request)
		if err != nil {
			if sdkErrorCode(err) == sdkErrAuthorizationDuplicate {
				continue
			}
			return errors.Wrapf(err, "authorizing SG %q -> SG %q for %q", sourceSG.ID, sgID, rule.Description)
		}
	}

	return nil
}

func (s *Service) describeSecurityGroup(sgID string) (bool, error) {
	request := &ecssdk.DescribeSecurityGroupsRequest{
		RegionId:        tea.String(s.scope.Region()),
		SecurityGroupId: tea.String(sgID),
	}

	response, err := s.client.DescribeSecurityGroups(request)
	if err != nil {
		if IsNotFound(err) {
			return false, nil
		}
		return false, errors.Wrapf(err, "describing security group %q", sgID)
	}

	if response.Body == nil || response.Body.SecurityGroups == nil {
		return false, nil
	}

	return len(response.Body.SecurityGroups.SecurityGroup) > 0, nil
}
