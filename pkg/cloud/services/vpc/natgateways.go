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
	"strings"
	"time"

	"github.com/alibabacloud-go/tea/tea"
	vpcsdk "github.com/alibabacloud-go/vpc-20160428/v7/client"
	"github.com/pkg/errors"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/tags"
)

// NAT gateway deletion is asynchronous; wait before continuing to EIP/VSwitch teardown.
const (
	natGatewayDeletionPollInterval = 15 * time.Second
	natGatewayDeletionPollTimeout  = 8 * time.Minute
)

// ReconcileNATGateways ensures NAT gateways exist for the cluster's public VSwitches.
// SNAT entries and default routes for private subnets are configured in ReconcileNATEgress (after EIP bind).
func (s *Service) ReconcileNATGateways() error {
	s.scope.Info("Reconciling NAT gateways")

	vpcSpec := s.scope.VPC()
	if vpcSpec.IsUnmanaged(s.scope.Name()) {
		s.scope.Info("Skipping NAT gateway reconciliation for unmanaged VPC")
		return nil
	}

	publicVSwitches := s.scope.VSwitches().FilterPublic()
	if len(publicVSwitches) == 0 {
		s.scope.Info("No public VSwitches, skipping NAT gateway creation")
		return nil
	}

	existing, err := s.describeNATGateways()
	if err != nil {
		return err
	}

	if len(existing) > 0 {
		s.scope.Info("NAT gateway already exists", "nat-gateway-id", existing[0].ID)
		// DescribeNatGateways often omits IpLists (EIP) while status is Creating/Configuring. Do not
		// replace status wholesale — that cleared persisted eipId and caused a new AllocateEipAddress
		// on every reconcile until the API started returning the bound EIP.
		prev := s.scope.Network().NATGateways
		s.scope.Network().NATGateways = mergeNATGatewayStatusPreserveEIP(prev, existing)
		return nil
	}

	clusterName := s.scope.KubernetesClusterName()
	vsw := publicVSwitches[0]

	natType := "Enhanced"
	internetChargeType := "PayByLcu"
	if vpcSpec.NATGateway != nil {
		if vpcSpec.NATGateway.NATType != "" {
			natType = vpcSpec.NATGateway.NATType
		}
		if vpcSpec.NATGateway.InternetChargeType != "" {
			internetChargeType = vpcSpec.NATGateway.InternetChargeType
		}
	}

	request := &vpcsdk.CreateNatGatewayRequest{
		RegionId:           tea.String(s.scope.Region()),
		VpcId:              tea.String(vpcSpec.ID),
		VSwitchId:          tea.String(vsw.GetResourceID()),
		NatType:            tea.String(natType),
		InternetChargeType: tea.String(internetChargeType),
		Name:               tea.String(fmt.Sprintf("%s-nat", clusterName)),
	}

	response, err := s.client.CreateNatGateway(request)
	if err != nil {
		return errors.Wrap(err, "creating NAT gateway")
	}

	natID := tea.StringValue(response.Body.NatGatewayId)
	s.scope.Info("Created NAT gateway", "nat-gateway-id", natID)

	var snatTableID string
	if response.Body.SnatTableIds != nil && len(response.Body.SnatTableIds.SnatTableId) > 0 {
		snatTableID = tea.StringValue(response.Body.SnatTableIds.SnatTableId[0])
	}

	natTags := tags.Build(tags.BuildParams{
		ClusterName: clusterName,
		Lifecycle:   infrav1.ResourceLifecycleOwned,
		Name:        tea.String(fmt.Sprintf("%s-nat", clusterName)),
		Additional:  s.scope.AdditionalTags(),
	})

	if err := s.tagNATGateway(natID, natTags); err != nil {
		s.scope.Info("Warning: failed to tag NAT gateway", "error", err)
	}

	status := infrav1.NATGatewayStatus{
		ID:          natID,
		VSwitchID:   vsw.GetResourceID(),
		ZoneID:      vsw.ZoneID,
		SNATTableID: snatTableID,
		Status:      "Creating",
		Tags:        natTags,
	}

	s.scope.Network().NATGateways = []infrav1.NATGatewayStatus{status}
	return nil
}

// DeleteNATGateways deletes all managed NAT gateways.
func (s *Service) DeleteNATGateways() error {
	s.scope.Info("Deleting NAT gateways")

	natObjs, err := s.listNatGatewaySDKObjects()
	if err != nil {
		return errors.Wrap(err, "listing NAT gateways for deletion")
	}

	managedVPC := !s.scope.VPC().IsUnmanaged(s.scope.Name())
	expectedName := fmt.Sprintf("%s-nat", s.scope.KubernetesClusterName())

	if len(natObjs) > 0 {
		for _, ngw := range natObjs {
			id := tea.StringValue(ngw.NatGatewayId)
			if id == "" {
				continue
			}
			tags := natTagsFromDescribeAPI(ngw.Tags)
			nameMatch := tea.StringValue(ngw.Name) == expectedName
			if !tags.HasOwned(s.scope.Name()) {
				if !managedVPC || !nameMatch {
					s.scope.Info("Skipping NAT gateway (not managed by this cluster)", "nat-gateway-id", id, "name", tea.StringValue(ngw.Name))
					continue
				}
			}
			if err := s.deleteNATGatewayByID(id); err != nil {
				return err
			}
		}
	} else {
		// API returned none (e.g. VPC ID cleared); fall back to status.
		for _, ngw := range s.scope.Network().NATGateways {
			if ngw.ID == "" {
				continue
			}
			if len(ngw.Tags) > 0 && !ngw.Tags.HasOwned(s.scope.Name()) {
				s.scope.Info("Skipping unmanaged NAT gateway", "nat-gateway-id", ngw.ID)
				continue
			}
			if err := s.deleteNATGatewayByID(ngw.ID); err != nil {
				return err
			}
		}
	}

	// Leave NATGateways in status until DeleteNetwork finishes EIP release so a failed ReleaseEipAddress
	// retry can still read allocation IDs from the last known NAT status.
	return nil
}

func (s *Service) deleteNATGatewayByID(id string) error {
	s.scope.Info("Deleting NAT gateway", "nat-gateway-id", id)
	request := &vpcsdk.DeleteNatGatewayRequest{
		RegionId:     tea.String(s.scope.Region()),
		NatGatewayId: tea.String(id),
		Force:        tea.Bool(true),
	}
	_, err := s.client.DeleteNatGateway(request)
	if err != nil {
		if IsNotFound(err) {
			return nil
		}
		if IsNATGatewayDeletingAtAPI(err) {
			s.scope.Info("NAT gateway delete already in progress; waiting for removal", "nat-gateway-id", id)
			return s.waitForNATGatewayRemoved(id)
		}
		return errors.Wrapf(err, "deleting NAT gateway %q", id)
	}
	s.scope.Info("DeleteNatGateway accepted; waiting for NAT gateway to be removed", "nat-gateway-id", id)
	return s.waitForNATGatewayRemoved(id)
}

func (s *Service) describeNATGatewayByID(id string) (*vpcsdk.DescribeNatGatewaysResponseBodyNatGatewaysNatGateway, error) {
	if id == "" {
		return nil, nil
	}
	request := &vpcsdk.DescribeNatGatewaysRequest{
		RegionId:     tea.String(s.scope.Region()),
		NatGatewayId: tea.String(id),
		PageNumber:   tea.Int32(1),
		PageSize:     tea.Int32(10),
	}
	response, err := s.client.DescribeNatGateways(request)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, errors.Wrap(err, "DescribeNatGateways")
	}
	if response.Body == nil || response.Body.NatGateways == nil || len(response.Body.NatGateways.NatGateway) == 0 {
		return nil, nil
	}
	return response.Body.NatGateways.NatGateway[0], nil
}

func (s *Service) waitForNATGatewayRemoved(id string) error {
	deadline := time.Now().Add(natGatewayDeletionPollTimeout)
	for {
		ngw, err := s.describeNATGatewayByID(id)
		if err != nil {
			return err
		}
		if ngw == nil {
			s.scope.Info("NAT gateway fully removed", "nat-gateway-id", id)
			return nil
		}
		if time.Now().After(deadline) {
			return errors.Errorf("timed out after %s waiting for NAT gateway %q to be fully removed (last status %q)",
				natGatewayDeletionPollTimeout, id, tea.StringValue(ngw.Status))
		}
		time.Sleep(natGatewayDeletionPollInterval)
	}
}

// listNatGatewaySDKObjects returns all NAT gateways in the cluster VPC (paginated).
func (s *Service) listNatGatewaySDKObjects() ([]*vpcsdk.DescribeNatGatewaysResponseBodyNatGatewaysNatGateway, error) {
	vpcID := s.scope.VPC().ID
	if vpcID == "" {
		return nil, nil
	}
	var all []*vpcsdk.DescribeNatGatewaysResponseBodyNatGatewaysNatGateway
	var page int32 = 1
	const pageSize int32 = 50
	for {
		request := &vpcsdk.DescribeNatGatewaysRequest{
			RegionId:   tea.String(s.scope.Region()),
			VpcId:      tea.String(vpcID),
			PageNumber: tea.Int32(page),
			PageSize:   tea.Int32(pageSize),
		}
		response, err := s.client.DescribeNatGateways(request)
		if err != nil {
			return nil, errors.Wrap(err, "DescribeNatGateways")
		}
		if response.Body == nil || response.Body.NatGateways == nil || len(response.Body.NatGateways.NatGateway) == 0 {
			break
		}
		batch := response.Body.NatGateways.NatGateway
		all = append(all, batch...)
		total := int32(0)
		if response.Body.TotalCount != nil {
			total = *response.Body.TotalCount
		}
		if int32(len(all)) >= total || int32(len(batch)) < pageSize {
			break
		}
		page++
	}
	return all, nil
}

func natTagsFromDescribeAPI(tags *vpcsdk.DescribeNatGatewaysResponseBodyNatGatewaysNatGatewayTags) infrav1.Tags {
	out := make(infrav1.Tags)
	if tags == nil || len(tags.Tag) == 0 {
		return out
	}
	for _, t := range tags.Tag {
		if t == nil {
			continue
		}
		k := tea.StringValue(t.TagKey)
		if k == "" {
			continue
		}
		out[k] = tea.StringValue(t.TagValue)
	}
	return out
}

// CreateSNATEntry creates an SNAT entry for the given VSwitch on the NAT gateway.
func (s *Service) CreateSNATEntry(snatTableID, vswitchID, snatIP string) (string, error) {
	s.scope.Info("Creating SNAT entry", "snat-table", snatTableID, "vswitch", vswitchID, "snat-ip", snatIP)

	request := &vpcsdk.CreateSnatEntryRequest{
		RegionId:        tea.String(s.scope.Region()),
		SnatTableId:     tea.String(snatTableID),
		SourceVSwitchId: tea.String(vswitchID),
		SnatIp:          tea.String(snatIP),
		SnatEntryName:   tea.String(fmt.Sprintf("snat-%s", vswitchID)),
	}

	response, err := s.client.CreateSnatEntry(request)
	if err != nil {
		return "", errors.Wrapf(err, "creating SNAT entry for VSwitch %q", vswitchID)
	}

	snatEntryID := tea.StringValue(response.Body.SnatEntryId)
	s.scope.Info("Created SNAT entry", "snat-entry-id", snatEntryID)
	return snatEntryID, nil
}

// natGatewayBelongsToCluster returns true if the DescribeNatGateways row is tagged or named for this cluster.
func natGatewayBelongsToCluster(ngw *vpcsdk.DescribeNatGatewaysResponseBodyNatGatewaysNatGateway, clusterName string) bool {
	if ngw == nil {
		return false
	}
	wantName := clusterName + "-nat"
	if strings.TrimSpace(tea.StringValue(ngw.Name)) == wantName {
		return true
	}
	tags := natTagsFromDescribeAPI(ngw.Tags)
	if tags.HasOwned(clusterName) {
		return true
	}
	if tags["Name"] == wantName {
		return true
	}
	return false
}

func natGatewayStatusFromSDK(ngw *vpcsdk.DescribeNatGatewaysResponseBodyNatGatewaysNatGateway) infrav1.NATGatewayStatus {
	status := infrav1.NATGatewayStatus{
		ID:     tea.StringValue(ngw.NatGatewayId),
		Status: tea.StringValue(ngw.Status),
		Tags:   natTagsFromDescribeAPI(ngw.Tags),
	}

	if ngw.NatGatewayPrivateInfo != nil {
		status.VSwitchID = tea.StringValue(ngw.NatGatewayPrivateInfo.VswitchId)
	}

	if ngw.SnatTableIds != nil && len(ngw.SnatTableIds.SnatTableId) > 0 {
		status.SNATTableID = tea.StringValue(ngw.SnatTableIds.SnatTableId[0])
	}

	if ngw.IpLists != nil && len(ngw.IpLists.IpList) > 0 {
		var bestAlloc, bestPub string
		for _, ip := range ngw.IpLists.IpList {
			if ip == nil {
				continue
			}
			alloc := tea.StringValue(ip.AllocationId)
			pub := tea.StringValue(ip.IpAddress)
			if alloc != "" && pub != "" {
				bestAlloc, bestPub = alloc, pub
				break
			}
			if alloc != "" {
				bestAlloc = alloc
			}
			if pub != "" {
				bestPub = pub
			}
		}
		status.EIPID = bestAlloc
		status.PublicIP = bestPub
	}

	return status
}

func (s *Service) describeNATGateways() ([]infrav1.NATGatewayStatus, error) {
	natObjs, err := s.listNatGatewaySDKObjects()
	if err != nil {
		return nil, err
	}
	if len(natObjs) == 0 {
		return nil, nil
	}

	clusterName := s.scope.KubernetesClusterName()
	gateways := make([]infrav1.NATGatewayStatus, 0, len(natObjs))
	for _, ngw := range natObjs {
		// Multi-NAT VPCs (shared or retries): only keep gateways named/tagged for this cluster so
		// status and ReconcileEIPs do not churn across unrelated NATs.
		if len(natObjs) > 1 && !natGatewayBelongsToCluster(ngw, clusterName) {
			continue
		}
		gateways = append(gateways, natGatewayStatusFromSDK(ngw))
	}
	// Sticky adoption: keep NAT IDs already recorded in status if they still exist in the VPC, even when
	// the name/tag filter excluded them (multi-NAT + eventual tag consistency) — avoids duplicate CreateNatGateway.
	seen := make(map[string]struct{}, len(gateways))
	for _, g := range gateways {
		if g.ID != "" {
			seen[g.ID] = struct{}{}
		}
	}
	for _, p := range s.scope.Network().NATGateways {
		if p.ID == "" {
			continue
		}
		if _, ok := seen[p.ID]; ok {
			continue
		}
		for _, ngw := range natObjs {
			if tea.StringValue(ngw.NatGatewayId) != p.ID {
				continue
			}
			gateways = append(gateways, natGatewayStatusFromSDK(ngw))
			seen[p.ID] = struct{}{}
			s.scope.Info("Retained NAT gateway from status (sticky adoption)", "nat-gateway-id", p.ID)
			break
		}
	}

	if len(gateways) == 0 && len(natObjs) > 0 {
		s.scope.Info("No NAT gateway matched cluster name/tags in multi-NAT VPC; falling back to listing all (inspect VPC for duplicates)",
			"vpc-id", s.scope.VPC().ID, "nat-count", len(natObjs))
		for _, ngw := range natObjs {
			gateways = append(gateways, natGatewayStatusFromSDK(ngw))
		}
	}

	return gateways, nil
}

func (s *Service) tagNATGateway(natID string, desired infrav1.Tags) error {
	sdkTags := make([]*vpcsdk.TagResourcesRequestTag, 0, len(desired))
	for k, v := range desired {
		sdkTags = append(sdkTags, &vpcsdk.TagResourcesRequestTag{
			Key:   tea.String(k),
			Value: tea.String(v),
		})
	}

	request := &vpcsdk.TagResourcesRequest{
		RegionId:     tea.String(s.scope.Region()),
		ResourceType: tea.String("NATGATEWAY"),
		ResourceId:   []*string{tea.String(natID)},
		Tag:          sdkTags,
	}

	_, err := s.client.TagResources(request)
	return err
}
