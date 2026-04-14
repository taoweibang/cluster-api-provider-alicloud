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

	"github.com/alibabacloud-go/tea/tea"
	vpcsdk "github.com/alibabacloud-go/vpc-20160428/v7/client"
	"github.com/pkg/errors"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

// ReconcileNATEgress adds a default route (0.0.0.0/0) to the NAT gateway on each private VSwitch's
// route table and creates SNAT entries so ECS instances can reach the internet. Call only after
// ReconcileEIPs has bound a public IP to the NAT gateway.
func (s *Service) ReconcileNATEgress() error {
	s.scope.Info("Reconciling NAT egress (private subnet routes and SNAT)")

	if s.scope.VPC().IsUnmanaged(s.scope.Name()) {
		return nil
	}

	cur := s.scope.Network().NATGateways
	fresh, err := s.describeNATGateways()
	if err != nil {
		return errors.Wrap(err, "refreshing NAT gateways for egress")
	}
	if len(fresh) == 0 {
		return nil
	}
	s.scope.Network().NATGateways = mergeNATGatewayStatusPreserveEIP(cur, fresh)

	nats := s.scope.Network().NATGateways
	nat := pickClusterNATGateway(nats, s.scope.KubernetesClusterName())
	if nat == nil || nat.ID == "" {
		return nil
	}
	// Routes and SNAT are rejected or ineffective while the gateway is still provisioning (控制台「待配置」).
	if st := strings.TrimSpace(nat.Status); st != "" && !strings.EqualFold(st, "Available") {
		return errors.Errorf("NAT gateway %q not yet Available (status=%q); retry after it finishes provisioning", nat.ID, nat.Status)
	}
	if nat.PublicIP == "" {
		s.scope.Info("Skipping NAT egress: NAT gateway has no public IP yet (EIP not associated)")
		return nil
	}
	if nat.SNATTableID == "" {
		return errors.Errorf("NAT gateway %q has no SNAT table ID; cannot configure SNAT", nat.ID)
	}

	snatVSw, err := s.listSNATSourceVSwitches(nat.ID)
	if err != nil {
		return err
	}

	for _, vsw := range s.scope.VSwitches().FilterPrivate() {
		vswID := vsw.GetResourceID()
		if vswID == "" {
			continue
		}
		rtID, err := s.vswitchRouteTableID(vswID)
		if err != nil {
			return err
		}
		if rtID != "" {
			if err := s.ensureDefaultRouteToNAT(rtID, nat.ID); err != nil {
				return err
			}
		}
		if _, ok := snatVSw[vswID]; ok {
			continue
		}
		if _, err := s.CreateSNATEntry(nat.SNATTableID, vswID, nat.PublicIP); err != nil {
			if isDuplicateSNATEntry(err) {
				s.scope.Info("SNAT entry already exists", "vswitch-id", vswID)
				continue
			}
			return errors.Wrapf(err, "SNAT for private VSwitch %q", vswID)
		}
		snatVSw[vswID] = struct{}{}
	}

	return nil
}

// DeleteNATGatewaySNATEntries removes SNAT table entries for managed NAT gateways in this VPC.
// Cleaning SNAT before NAT deletion avoids dependency/race issues; DeleteNatGateway(Force) can also
// remove SNAT, but explicit delete keeps teardown predictable.
func (s *Service) DeleteNATGatewaySNATEntries() error {
	s.scope.Info("Deleting NAT gateway SNAT entries (before EIP unbind)")

	natObjs, err := s.listNatGatewaySDKObjects()
	if err != nil {
		return errors.Wrap(err, "listing NAT gateways for SNAT cleanup")
	}

	managedVPC := !s.scope.VPC().IsUnmanaged(s.scope.Name())
	expectedName := fmt.Sprintf("%s-nat", s.scope.KubernetesClusterName())

	deleteForGateway := func(id string) error {
		if id == "" {
			return nil
		}
		return s.deleteAllSNATEntriesForNatGateway(id)
	}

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
					s.scope.Info("Skipping SNAT cleanup for NAT gateway (not managed by this cluster)", "nat-gateway-id", id, "name", tea.StringValue(ngw.Name))
					continue
				}
			}
			if err := deleteForGateway(id); err != nil {
				return err
			}
		}
		return nil
	}

	// API returned none (e.g. VPC ID cleared); fall back to status (same as DeleteNATGateways).
	for _, ngw := range s.scope.Network().NATGateways {
		if ngw.ID == "" {
			continue
		}
		if len(ngw.Tags) > 0 && !ngw.Tags.HasOwned(s.scope.Name()) {
			s.scope.Info("Skipping SNAT cleanup for NAT gateway from status (unmanaged)", "nat-gateway-id", ngw.ID)
			continue
		}
		if err := deleteForGateway(ngw.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) deleteAllSNATEntriesForNatGateway(natGatewayID string) error {
	page := int32(1)
	const pageSize int32 = 50
	for {
		req := &vpcsdk.DescribeSnatTableEntriesRequest{
			RegionId:     tea.String(s.scope.Region()),
			NatGatewayId: tea.String(natGatewayID),
			PageNumber:   tea.Int32(page),
			PageSize:     tea.Int32(pageSize),
		}
		resp, err := s.client.DescribeSnatTableEntries(req)
		if err != nil {
			if IsNotFound(err) {
				return nil
			}
			return errors.Wrap(err, "DescribeSnatTableEntries")
		}
		if resp.Body == nil || resp.Body.SnatTableEntries == nil || len(resp.Body.SnatTableEntries.SnatTableEntry) == 0 {
			break
		}
		entries := resp.Body.SnatTableEntries.SnatTableEntry
		for _, e := range entries {
			if e == nil {
				continue
			}
			entryID := tea.StringValue(e.SnatEntryId)
			tableID := tea.StringValue(e.SnatTableId)
			if entryID == "" || tableID == "" {
				continue
			}
			delReq := &vpcsdk.DeleteSnatEntryRequest{
				RegionId:    tea.String(s.scope.Region()),
				SnatTableId: tea.String(tableID),
				SnatEntryId: tea.String(entryID),
			}
			_, delErr := s.client.DeleteSnatEntry(delReq)
			if delErr != nil && !IsNotFound(delErr) {
				return errors.Wrapf(delErr, "deleting SNAT entry %q on NAT gateway %q", entryID, natGatewayID)
			}
			s.scope.Info("Deleted SNAT entry", "snat-entry-id", entryID, "nat-gateway-id", natGatewayID)
		}
		if int32(len(entries)) < pageSize {
			break
		}
		page++
	}
	return nil
}

func pickClusterNATGateway(nats []infrav1.NATGatewayStatus, clusterName string) *infrav1.NATGatewayStatus {
	wantName := clusterName + "-nat"
	var owned *infrav1.NATGatewayStatus
	var withEIP *infrav1.NATGatewayStatus
	var fallback *infrav1.NATGatewayStatus
	for i := range nats {
		n := &nats[i]
		if n.ID == "" {
			continue
		}
		if fallback == nil {
			fallback = n
		}
		if n.EIPID != "" && withEIP == nil {
			withEIP = n
		}
		if n.Tags != nil {
			if n.Tags["Name"] == wantName {
				return n
			}
			if n.Tags.HasOwned(clusterName) {
				owned = n
			}
		}
	}
	if owned != nil {
		return owned
	}
	// Prefer a gateway that already has an EIP so DescribeNatGateways omitting IpLists does not flip
	// the chosen NAT between reconciles when multiple gateways exist in status (fallback path).
	if withEIP != nil {
		return withEIP
	}
	return fallback
}

func mergeNATGatewayStatusPreserveEIP(cur, fresh []infrav1.NATGatewayStatus) []infrav1.NATGatewayStatus {
	byID := make(map[string]infrav1.NATGatewayStatus, len(cur))
	for _, n := range cur {
		if n.ID != "" {
			byID[n.ID] = n
		}
	}
	for i := range fresh {
		prev, ok := byID[fresh[i].ID]
		if !ok {
			continue
		}
		if fresh[i].PublicIP == "" && prev.PublicIP != "" {
			fresh[i].PublicIP = prev.PublicIP
		}
		if fresh[i].EIPID == "" && prev.EIPID != "" {
			fresh[i].EIPID = prev.EIPID
		}
		if fresh[i].SNATTableID == "" && prev.SNATTableID != "" {
			fresh[i].SNATTableID = prev.SNATTableID
		}
	}
	return fresh
}

func (s *Service) vswitchRouteTableID(vswID string) (string, error) {
	sw, err := s.describeVSwitch(vswID)
	if err != nil {
		return "", err
	}
	if sw == nil || sw.RouteTable == nil || sw.RouteTable.RouteTableId == nil {
		return "", nil
	}
	return tea.StringValue(sw.RouteTable.RouteTableId), nil
}

func (s *Service) ensureDefaultRouteToNAT(routeTableID, natGatewayID string) error {
	req := &vpcsdk.CreateRouteEntryRequest{
		RegionId:             tea.String(s.scope.Region()),
		RouteTableId:         tea.String(routeTableID),
		DestinationCidrBlock: tea.String("0.0.0.0/0"),
		NextHopType:          tea.String("NatGateway"),
		NextHopId:            tea.String(natGatewayID),
	}
	_, err := s.client.CreateRouteEntry(req)
	if err != nil {
		if isDuplicateRouteEntry(err) {
			s.scope.Info("Default route to NAT already exists", "route-table", routeTableID, "nat-gateway", natGatewayID)
			return nil
		}
		return errors.Wrapf(err, "CreateRouteEntry 0.0.0.0/0 -> NAT %q on route table %q", natGatewayID, routeTableID)
	}
	s.scope.Info("Created default route to NAT", "route-table", routeTableID, "nat-gateway", natGatewayID)
	return nil
}

func (s *Service) listSNATSourceVSwitches(natGatewayID string) (map[string]struct{}, error) {
	out := make(map[string]struct{})
	var page int32 = 1
	const pageSize int32 = 50
	for {
		req := &vpcsdk.DescribeSnatTableEntriesRequest{
			RegionId:     tea.String(s.scope.Region()),
			NatGatewayId: tea.String(natGatewayID),
			PageNumber:   tea.Int32(page),
			PageSize:     tea.Int32(pageSize),
		}
		resp, err := s.client.DescribeSnatTableEntries(req)
		if err != nil {
			return nil, errors.Wrap(err, "DescribeSnatTableEntries")
		}
		if resp.Body == nil || resp.Body.SnatTableEntries == nil || len(resp.Body.SnatTableEntries.SnatTableEntry) == 0 {
			break
		}
		for _, e := range resp.Body.SnatTableEntries.SnatTableEntry {
			if e == nil {
				continue
			}
			vid := tea.StringValue(e.SourceVSwitchId)
			if vid != "" {
				out[vid] = struct{}{}
			}
		}
		total := int32(0)
		if resp.Body.TotalCount != nil {
			total = *resp.Body.TotalCount
		}
		if int32(len(out)) >= total || int32(len(resp.Body.SnatTableEntries.SnatTableEntry)) < pageSize {
			break
		}
		page++
	}
	return out, nil
}

func isDuplicateRouteEntry(err error) bool {
	if err == nil {
		return false
	}
	c := sdkErrorCode(err)
	switch c {
	case "RouteEntryAlreadyExists", "InvalidRouteEntry.AlreadyExists", "EntryAlreadyExists",
		"IncorrectRouteEntryStatus", "RouterEntryExist.Duplicate":
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate") || strings.Contains(msg, "already exist")
}

func isDuplicateSNATEntry(err error) bool {
	if err == nil {
		return false
	}
	c := sdkErrorCode(err)
	switch c {
	case "SnatEntryExist.Duplicate", "InvalidSnatEntry.Duplicate", "EntryAlreadyExists":
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate") || strings.Contains(msg, "already exist")
}
