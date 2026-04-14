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
	"strings"

	ecssdk "github.com/alibabacloud-go/ecs-20140526/v4/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/pkg/errors"
)

// revokeCrossReferencesBeforeDelete removes rules on other security groups that reference targetSGID
// as ingress SourceGroupId or egress DestGroupId. Alibaba Cloud returns DependencyViolation otherwise.
func (s *Service) revokeCrossReferencesBeforeDelete(targetSGID string) error {
	if targetSGID == "" {
		return nil
	}

	hosts := make(map[string]struct{})
	if net := s.scope.Network().SecurityGroups; net != nil {
		for _, sg := range net {
			if sg.ID != "" && sg.ID != targetSGID {
				hosts[sg.ID] = struct{}{}
			}
		}
	}
	for _, id := range s.describeReferencingSecurityGroupIDs(targetSGID) {
		if id != "" && id != targetSGID {
			hosts[id] = struct{}{}
		}
	}

	for hostID := range hosts {
		if err := s.revokeIngressRulesWithSourceGroup(hostID, targetSGID); err != nil {
			return err
		}
		if err := s.revokeEgressRulesWithDestGroup(hostID, targetSGID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) describeReferencingSecurityGroupIDs(targetSGID string) []string {
	req := &ecssdk.DescribeSecurityGroupReferencesRequest{
		RegionId:        tea.String(s.scope.Region()),
		SecurityGroupId: []*string{tea.String(targetSGID)},
	}
	resp, err := s.client.DescribeSecurityGroupReferences(req)
	if err != nil {
		s.scope.Info("DescribeSecurityGroupReferences failed (continuing with cluster SG map only)", "sg-id", targetSGID, "error", err.Error())
		return nil
	}
	if resp == nil || resp.Body == nil || resp.Body.SecurityGroupReferences == nil {
		return nil
	}
	var out []string
	for _, ref := range resp.Body.SecurityGroupReferences.SecurityGroupReference {
		if ref == nil || ref.ReferencingSecurityGroups == nil {
			continue
		}
		for _, rg := range ref.ReferencingSecurityGroups.ReferencingSecurityGroup {
			if rg == nil {
				continue
			}
			id := tea.StringValue(rg.SecurityGroupId)
			if id != "" {
				out = append(out, id)
			}
		}
	}
	return out
}

func (s *Service) revokeIngressRulesWithSourceGroup(hostSGID, sourceSGID string) error {
	return s.walkSecurityGroupPermissions(hostSGID, "ingress", func(perm *ecssdk.DescribeSecurityGroupAttributeResponseBodyPermissionsPermission) error {
		if perm == nil {
			return nil
		}
		if tea.StringValue(perm.SourceGroupId) != sourceSGID {
			return nil
		}
		return s.revokeOneIngressPermission(hostSGID, perm)
	})
}

func (s *Service) revokeEgressRulesWithDestGroup(hostSGID, destSGID string) error {
	return s.walkSecurityGroupPermissions(hostSGID, "egress", func(perm *ecssdk.DescribeSecurityGroupAttributeResponseBodyPermissionsPermission) error {
		if perm == nil {
			return nil
		}
		if tea.StringValue(perm.DestGroupId) != destSGID {
			return nil
		}
		return s.revokeOneEgressPermission(hostSGID, perm)
	})
}

func (s *Service) walkSecurityGroupPermissions(
	sgID string,
	direction string,
	fn func(*ecssdk.DescribeSecurityGroupAttributeResponseBodyPermissionsPermission) error,
) error {
	var nextToken *string
	for {
		req := &ecssdk.DescribeSecurityGroupAttributeRequest{
			RegionId:        tea.String(s.scope.Region()),
			SecurityGroupId: tea.String(sgID),
			Direction:       tea.String(direction),
			MaxResults:      tea.Int32(500),
			NicType:         tea.String("intranet"),
		}
		if nextToken != nil {
			req.NextToken = nextToken
		}
		resp, err := s.client.DescribeSecurityGroupAttribute(req)
		if err != nil {
			if IsNotFound(err) {
				return nil
			}
			return errors.Wrapf(err, "DescribeSecurityGroupAttribute %s for %q", direction, sgID)
		}
		if resp == nil || resp.Body == nil || resp.Body.Permissions == nil {
			break
		}
		for _, perm := range resp.Body.Permissions.Permission {
			if err := fn(perm); err != nil {
				return err
			}
		}
		if resp.Body.NextToken == nil || tea.StringValue(resp.Body.NextToken) == "" {
			break
		}
		nextToken = resp.Body.NextToken
	}
	return nil
}

func (s *Service) revokeOneIngressPermission(hostSGID string, perm *ecssdk.DescribeSecurityGroupAttributeResponseBodyPermissionsPermission) error {
	proto := tea.StringValue(perm.IpProtocol)
	portRange := tea.StringValue(perm.PortRange)
	sourceGroup := tea.StringValue(perm.SourceGroupId)
	if sourceGroup == "" || portRange == "" || proto == "" {
		return nil
	}
	policy := tea.StringValue(perm.Policy)
	if policy == "" {
		policy = "accept"
	}
	rp := &ecssdk.RevokeSecurityGroupRequestPermissions{
		IpProtocol:    tea.String(proto),
		PortRange:     tea.String(portRange),
		SourceGroupId: tea.String(sourceGroup),
		Policy:        tea.String(policy),
		NicType:       tea.String("intranet"),
	}
	if perm.Description != nil && tea.StringValue(perm.Description) != "" {
		rp.Description = perm.Description
	}
	if perm.Priority != nil && tea.StringValue(perm.Priority) != "" {
		rp.Priority = perm.Priority
	}
	_, err := s.client.RevokeSecurityGroup(&ecssdk.RevokeSecurityGroupRequest{
		RegionId:        tea.String(s.scope.Region()),
		SecurityGroupId: tea.String(hostSGID),
		Permissions:     []*ecssdk.RevokeSecurityGroupRequestPermissions{rp},
	})
	if err != nil && !isIgnorableRevokeError(err) {
		return errors.Wrapf(err, "RevokeSecurityGroup ingress on %q (source %q)", hostSGID, sourceGroup)
	}
	return nil
}

func (s *Service) revokeOneEgressPermission(hostSGID string, perm *ecssdk.DescribeSecurityGroupAttributeResponseBodyPermissionsPermission) error {
	proto := tea.StringValue(perm.IpProtocol)
	portRange := tea.StringValue(perm.PortRange)
	destGroup := tea.StringValue(perm.DestGroupId)
	if destGroup == "" || portRange == "" || proto == "" {
		return nil
	}
	policy := tea.StringValue(perm.Policy)
	if policy == "" {
		policy = "accept"
	}
	rp := &ecssdk.RevokeSecurityGroupEgressRequestPermissions{
		IpProtocol:  tea.String(proto),
		PortRange:   tea.String(portRange),
		DestGroupId: tea.String(destGroup),
		Policy:      tea.String(policy),
		NicType:     tea.String("intranet"),
	}
	if perm.Description != nil && tea.StringValue(perm.Description) != "" {
		rp.Description = perm.Description
	}
	if perm.Priority != nil && tea.StringValue(perm.Priority) != "" {
		rp.Priority = perm.Priority
	}
	_, err := s.client.RevokeSecurityGroupEgress(&ecssdk.RevokeSecurityGroupEgressRequest{
		RegionId:        tea.String(s.scope.Region()),
		SecurityGroupId: tea.String(hostSGID),
		Permissions:     []*ecssdk.RevokeSecurityGroupEgressRequestPermissions{rp},
	})
	if err != nil && !isIgnorableRevokeError(err) {
		return errors.Wrapf(err, "RevokeSecurityGroupEgress on %q (dest %q)", hostSGID, destGroup)
	}
	return nil
}

func isIgnorableRevokeError(err error) bool {
	if err == nil {
		return true
	}
	c := sdkErrorCode(err)
	if c == "" {
		return false
	}
	if strings.HasSuffix(c, ".NotFound") {
		return true
	}
	switch c {
	case "InvalidSecurityGroupRule.NotFound", "InvalidPermission.NotFound", "RuleNotFound":
		return true
	default:
		return false
	}
}
