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
	"fmt"
	"hash/fnv"
	"math/rand"
	"net"
	"sort"
	"strings"

	"github.com/alibabacloud-go/tea/tea"
	vpcsdk "github.com/alibabacloud-go/vpc-20160428/v7/client"
	"github.com/pkg/errors"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/tags"
)

// ReconcileVSwitches ensures all configured VSwitches exist.
func (s *Service) ReconcileVSwitches() error {
	s.scope.Info("Reconciling VSwitches")

	vswitches := s.scope.VSwitches()
	if len(vswitches) == 0 && s.scope.VPC().ID != "" {
		planned, err := s.planDefaultVSwitches()
		if err != nil {
			return errors.Wrap(err, "planning default VSwitches")
		}
		vswitches = planned
		s.scope.SetVSwitches(vswitches)
		s.scope.Info("Planned default VSwitches for empty network spec", "count", len(vswitches))
	}
	for i := range vswitches {
		if err := s.reconcileVSwitch(&vswitches[i]); err != nil {
			return err
		}
	}
	s.scope.SetVSwitches(vswitches)

	// Persist VSwitches before later steps (SG, SLB, machines) so other reconcilers see resource IDs
	// without waiting for the full cluster reconcile defer patch.
	if err := s.scope.PatchObject(); err != nil {
		return errors.Wrap(err, "patching AliCloudCluster after VSwitches reconcile")
	}

	return nil
}

// DeleteVSwitches deletes all managed VSwitches.
func (s *Service) DeleteVSwitches() error {
	s.scope.Info("Deleting VSwitches")

	for _, vsw := range s.scope.VSwitches() {
		resourceID := vsw.GetResourceID()
		if resourceID == "" || !vsw.Tags.HasOwned(s.scope.Name()) {
			s.scope.Info("Skipping unmanaged VSwitch", "vswitch-id", resourceID)
			continue
		}

		s.scope.Info("Deleting VSwitch", "vswitch-id", resourceID)

		request := &vpcsdk.DeleteVSwitchRequest{
			VSwitchId: tea.String(resourceID),
		}

		_, err := s.client.DeleteVSwitch(request)
		if err != nil {
			if IsNotFound(err) {
				continue
			}
			return errors.Wrapf(err, "deleting VSwitch %q", resourceID)
		}

		s.scope.Info("Deleted VSwitch", "vswitch-id", resourceID)
	}

	return nil
}

func (s *Service) reconcileVSwitch(spec *infrav1.VSwitchSpec) error {
	// Skip entirely if spec has no ID at all — this can happen when clusterctl renders a
	// template variable as an empty string (e.g. ALICLOUD_VSWITCH_IDS not set).
	if spec.ID == "" && spec.ResourceID == "" {
		s.scope.Info("Skipping VSwitch with empty ID — ALICLOUD_VSWITCH_IDS may not be set")
		return nil
	}

	resourceID := spec.GetResourceID()

	// Check for an existing VSwitch by ResourceID (managed) or by cloud ID (vsw-*).
	// On a managed VPC, api/v1beta2 allows placeholder IDs (any value not starting with
	// "vsw-") until the provider creates the VSwitch and sets ResourceID — do not
	// DescribeVSwitches on those names. Unmanaged (BYO) VPCs must reference real vsw-* IDs.
	lookupID := spec.ResourceID
	if lookupID == "" && spec.ID != "" {
		if strings.HasPrefix(spec.ID, "vsw-") || s.scope.VPC().IsUnmanaged(s.scope.Name()) {
			lookupID = spec.ID
		}
	}
	if lookupID != "" {
		existing, err := s.describeVSwitch(lookupID)
		if err != nil {
			return err
		}
		if existing != nil {
			s.scope.Info("VSwitch already exists", "vswitch-id", lookupID)
			// Populate ResourceID so downstream code can reference the actual cloud ID.
			if spec.ResourceID == "" {
				spec.ResourceID = lookupID
			}
			return s.ensureVSwitchTags(spec)
		}
	}

	if spec.Tags.HasOwned(s.scope.Name()) && resourceID != "" {
		return errors.Errorf("managed VSwitch %q not found", resourceID)
	}

	// Cloud VSwitch id (vsw-*) was given but does not exist.
	if spec.ID != "" && spec.ResourceID == "" && strings.HasPrefix(spec.ID, "vsw-") {
		return errors.Errorf("VSwitch %q not found", spec.ID)
	}
	// Unmanaged VPC: only real vsw-* references are valid.
	if spec.ID != "" && spec.ResourceID == "" && s.scope.VPC().IsUnmanaged(s.scope.Name()) {
		return errors.Errorf("unmanaged VPC VSwitch %q not found or invalid id (expected vsw-...)", spec.ID)
	}

	s.scope.Info("Creating VSwitch", "zone", spec.ZoneID, "cidr", spec.CIDRBlock)

	clusterName := s.scope.KubernetesClusterName()
	role := infrav1.PrivateRoleTagValue
	if spec.IsPublic {
		role = infrav1.PublicRoleTagValue
	}

	vswName := fmt.Sprintf("%s-%s-%s", clusterName, role, spec.ZoneID)

	request := &vpcsdk.CreateVSwitchRequest{
		RegionId:    tea.String(s.scope.Region()),
		ZoneId:      tea.String(spec.ZoneID),
		CidrBlock:   tea.String(spec.CIDRBlock),
		VpcId:       tea.String(s.scope.VPC().ID),
		VSwitchName: tea.String(vswName),
	}

	if spec.Description != "" {
		request.Description = tea.String(spec.Description)
	}

	response, err := s.client.CreateVSwitch(request)
	if err != nil {
		return errors.Wrapf(err, "creating VSwitch in zone %q", spec.ZoneID)
	}

	vswID := tea.StringValue(response.Body.VSwitchId)
	s.scope.Info("Created VSwitch", "vswitch-id", vswID)

	spec.ResourceID = vswID

	desired := tags.Build(tags.BuildParams{
		ClusterName: clusterName,
		Lifecycle:   infrav1.ResourceLifecycleOwned,
		Name:        tea.String(vswName),
		Role:        tea.String(role),
		Additional:  s.vswitchAdditionalTags(clusterName, spec.IsPublic),
	})

	if err := s.tagVSwitchResources(vswID, desired); err != nil {
		return err
	}
	spec.Tags = desired

	return nil
}

func (s *Service) describeVSwitch(vswID string) (*vpcsdk.DescribeVSwitchesResponseBodyVSwitchesVSwitch, error) {
	request := &vpcsdk.DescribeVSwitchesRequest{
		RegionId:  tea.String(s.scope.Region()),
		VSwitchId: tea.String(vswID),
	}

	response, err := s.client.DescribeVSwitches(request)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, errors.Wrapf(err, "describing VSwitch %q", vswID)
	}

	if response.Body == nil || response.Body.VSwitches == nil || len(response.Body.VSwitches.VSwitch) == 0 {
		return nil, nil
	}

	return response.Body.VSwitches.VSwitch[0], nil
}

// VSwitch-level tags required by the AliCloud cloud-controller-manager (CCM) to select
// VSwitches when creating SLBs for Services of type LoadBalancer.
// AliCloud uses "slb" in place of AWS "elb" to reflect the AliCloud product name.
// The CAPA equivalent uses kubernetes.io/role/internal-elb and kubernetes.io/role/elb.
const (
	internalLoadBalancerTag = "kubernetes.io/role/internal-slb"
	externalLoadBalancerTag = "kubernetes.io/role/slb"
)

func (s *Service) ensureVSwitchTags(spec *infrav1.VSwitchSpec) error {
	unmanagedVPC := s.scope.VPC().IsUnmanaged(s.scope.Name())
	clusterName := s.scope.KubernetesClusterName()
	role := infrav1.PrivateRoleTagValue
	if spec.IsPublic {
		role = infrav1.PublicRoleTagValue
	}

	var desired infrav1.Tags
	if unmanagedVPC {
		// BYO VSwitch: never write "owned" — that would cause DeleteVSwitches to skip
		// the VSwitch (correct), but also prevent the VPC from being identified as unmanaged
		// after a controller restart. Apply only the cloud-provider tags needed by the CCM.
		desired = s.buildVSwitchCloudProviderTags(clusterName, spec.IsPublic)
	} else {
		desired = tags.Build(tags.BuildParams{
			ClusterName: clusterName,
			Lifecycle:   infrav1.ResourceLifecycleOwned,
			Role:        tea.String(role),
			Additional:  s.vswitchAdditionalTags(clusterName, spec.IsPublic),
		})
	}

	toApply := tags.EnsureTags(spec.Tags, desired)
	if len(toApply) == 0 {
		return nil
	}

	return s.tagVSwitchResources(spec.GetResourceID(), desired)
}

// buildVSwitchCloudProviderTags returns the minimal set of tags required by the AliCloud CCM
// for a BYO (unmanaged) VSwitch. The cluster lifecycle tag is set to "shared" so the CCM
// can discover the VSwitch without CAPALI claiming ownership.
func (s *Service) buildVSwitchCloudProviderTags(clusterName string, isPublic bool) infrav1.Tags {
	t := infrav1.Tags{
		infrav1.ClusterKey(clusterName): string(infrav1.ResourceLifecycleShared),
	}
	if isPublic {
		t[externalLoadBalancerTag] = "1"
	} else {
		t[internalLoadBalancerTag] = "1"
	}
	return t
}

// vswitchAdditionalTags returns AdditionalTags merged with the CCM LB-role tags for managed VSwitches.
func (s *Service) vswitchAdditionalTags(_ string, isPublic bool) infrav1.Tags {
	additional := make(infrav1.Tags)
	for k, v := range s.scope.AdditionalTags() {
		additional[k] = v
	}
	if isPublic {
		additional[externalLoadBalancerTag] = "1"
	} else {
		additional[internalLoadBalancerTag] = "1"
	}
	return additional
}

func (s *Service) tagVSwitchResources(vswID string, desired infrav1.Tags) error {
	sdkTags := make([]*vpcsdk.TagResourcesRequestTag, 0, len(desired))
	for k, v := range desired {
		sdkTags = append(sdkTags, &vpcsdk.TagResourcesRequestTag{
			Key:   tea.String(k),
			Value: tea.String(v),
		})
	}

	request := &vpcsdk.TagResourcesRequest{
		RegionId:     tea.String(s.scope.Region()),
		ResourceType: tea.String("VSWITCH"),
		ResourceId:   []*string{tea.String(vswID)},
		Tag:          sdkTags,
	}

	_, err := s.client.TagResources(request)
	return errors.Wrapf(err, "tagging VSwitch %q", vswID)
}

// planDefaultVSwitches builds private + public VSwitch specs per AZ when the user did not specify any
// (same idea as CAPA auto-creating subnets from the VPC CIDR).
func (s *Service) planDefaultVSwitches() (infrav1.VSwitches, error) {
	zones, err := s.selectZonesForVPC()
	if err != nil {
		return nil, err
	}
	if len(zones) == 0 {
		return nil, errors.New("no availability zones available for region")
	}

	vpcSpec := s.scope.VPC()
	baseCIDR := vpcSpec.CIDRBlock
	if baseCIDR == "" {
		baseCIDR = "10.0.0.0/16"
	}

	schema := infrav1.VSwitchSchemaPreferPrivate
	if vpcSpec.VSwitchSchema != nil {
		schema = *vpcSpec.VSwitchSchema
	}

	var out infrav1.VSwitches
	subnetIdx := 0
	for _, zone := range zones {
		if schema == infrav1.VSwitchSchemaPreferPrivate {
			privCIDR, err := vpcSubnetCIDR24(baseCIDR, subnetIdx)
			if err != nil {
				return nil, err
			}
			subnetIdx++
			pubCIDR, err := vpcSubnetCIDR24(baseCIDR, subnetIdx)
			if err != nil {
				return nil, err
			}
			subnetIdx++
			out = append(out,
				infrav1.VSwitchSpec{
					ID:        fmt.Sprintf("private-%s", zone),
					CIDRBlock: privCIDR,
					ZoneID:    zone,
					IsPublic:  false,
				},
				infrav1.VSwitchSpec{
					ID:        fmt.Sprintf("public-%s", zone),
					CIDRBlock: pubCIDR,
					ZoneID:    zone,
					IsPublic:  true,
				},
			)
		} else {
			pubCIDR, err := vpcSubnetCIDR24(baseCIDR, subnetIdx)
			if err != nil {
				return nil, err
			}
			subnetIdx++
			privCIDR, err := vpcSubnetCIDR24(baseCIDR, subnetIdx)
			if err != nil {
				return nil, err
			}
			subnetIdx++
			out = append(out,
				infrav1.VSwitchSpec{
					ID:        fmt.Sprintf("public-%s", zone),
					CIDRBlock: pubCIDR,
					ZoneID:    zone,
					IsPublic:  true,
				},
				infrav1.VSwitchSpec{
					ID:        fmt.Sprintf("private-%s", zone),
					CIDRBlock: privCIDR,
					ZoneID:    zone,
					IsPublic:  false,
				},
			)
		}
	}
	return out, nil
}

func (s *Service) selectZonesForVPC() ([]string, error) {
	resp, err := s.client.DescribeZones(&vpcsdk.DescribeZonesRequest{
		RegionId: tea.String(s.scope.Region()),
	})
	if err != nil {
		return nil, errors.Wrap(err, "DescribeZones")
	}
	if resp.Body == nil || resp.Body.Zones == nil {
		return nil, errors.New("DescribeZones returned empty zones")
	}
	zones := resp.Body.Zones.Zone
	ids := make([]string, 0, len(zones))
	for _, z := range zones {
		if z == nil || z.ZoneId == nil || tea.StringValue(z.ZoneId) == "" {
			continue
		}
		ids = append(ids, tea.StringValue(z.ZoneId))
	}
	sort.Strings(ids)

	vpcSpec := s.scope.VPC()
	limit := 3
	if vpcSpec.AvailabilityZoneUsageLimit != nil && *vpcSpec.AvailabilityZoneUsageLimit > 0 {
		limit = *vpcSpec.AvailabilityZoneUsageLimit
	}
	if vpcSpec.AvailabilityZoneSelection != nil && *vpcSpec.AvailabilityZoneSelection == infrav1.AZSelectionSchemeRandom {
		// Deterministic per cluster+region: time-based shuffle changed AZ order every reconcile while
		// spec.vswitches was still empty, which remapped /24 subnets to different zones and looked like churn.
		h := fnv.New32a()
		_, _ = h.Write([]byte(s.scope.Name()))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(s.scope.Region()))
		rng := rand.New(rand.NewSource(int64(h.Sum32()))) //nolint:gosec // non-crypto: stable AZ order for planning
		rng.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	}
	if len(ids) > limit {
		ids = ids[:limit]
	}
	return ids, nil
}

func vpcSubnetCIDR24(vpcCIDR string, index int) (string, error) {
	if index < 0 {
		return "", errors.New("subnet index must be non-negative")
	}
	_, ipNet, err := net.ParseCIDR(vpcCIDR)
	if err != nil {
		return "", errors.Wrapf(err, "parse VPC CIDR %q", vpcCIDR)
	}
	ip := ipNet.IP.To4()
	if ip == nil {
		return "", errors.Errorf("VPC CIDR %q must be IPv4", vpcCIDR)
	}
	base := uint32(ip[0])<<24 | uint32(ip[1])<<16 | uint32(ip[2])<<8 | uint32(ip[3])
	inc := uint32(index) * 256
	addr := base + inc
	if !ipNet.Contains(net.IPv4(byte(addr>>24), byte(addr>>16), byte(addr>>8), byte(addr))) {
		return "", errors.Errorf("subnet index %d falls outside VPC %s", index, vpcCIDR)
	}
	return fmt.Sprintf("%d.%d.%d.%d/24", byte(addr>>24), byte(addr>>16), byte(addr>>8), byte(addr)), nil
}
