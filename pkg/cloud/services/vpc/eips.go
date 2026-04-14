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
	"strings"
	"time"

	"github.com/alibabacloud-go/tea/tea"
	vpcsdk "github.com/alibabacloud-go/vpc-20160428/v7/client"
	"github.com/pkg/errors"
)

const (
	// Poll DescribeEipAddresses after DeleteNatGateway(Force): unbind is asynchronous.
	eipUnbindPollMaxAttempts = 60
	eipUnbindPollInterval    = 5 * time.Second
	eipReleaseMaxAttempts    = 18
	eipReleaseInterval       = 5 * time.Second
)

// ReconcileEIPs allocates and binds EIPs to NAT gateways.
func (s *Service) ReconcileEIPs() error {
	s.scope.Info("Reconciling EIPs")

	network := s.scope.Network()
	nats := network.NATGateways
	picked := pickClusterNATGateway(nats, s.scope.KubernetesClusterName())
	// Always rebuild from current NAT gateway records — never append across reconciles (that duplicated IPs in status).
	summaryIPs := make([]string, 0, len(nats))

	for i := range nats {
		if picked != nil && nats[i].ID != picked.ID {
			continue
		}
		if nats[i].EIPID != "" {
			s.scope.Info("EIP already associated with NAT gateway", "nat-gateway-id", nats[i].ID, "eip-id", nats[i].EIPID)
			if nats[i].PublicIP != "" {
				summaryIPs = append(summaryIPs, nats[i].PublicIP)
			}
			continue
		}

		allocationID, publicIP, err := s.allocateEIP()
		if err != nil {
			return errors.Wrapf(err, "allocating EIP for NAT gateway %q", nats[i].ID)
		}

		if err := s.associateEIP(allocationID, nats[i].ID, "Nat"); err != nil {
			// Avoid leaking an unbound EIP on transient associate failures (next reconcile would allocate again).
			if relErr := s.releaseEIP(allocationID); relErr != nil {
				s.scope.Info("Warning: failed to release EIP after associate failure", "eip-id", allocationID, "release-error", relErr.Error())
			}
			return errors.Wrapf(err, "associating EIP %q with NAT gateway %q", allocationID, nats[i].ID)
		}

		network.NATGateways[i].EIPID = allocationID
		network.NATGateways[i].PublicIP = publicIP
		summaryIPs = append(summaryIPs, publicIP)
	}

	network.NATGatewayIPs = summaryIPs
	return nil
}

// managedClusterNATEIPAllocations returns EIP allocation IDs for this cluster's managed NAT gateway
// (same filters as the former pre-NAT-delete unbind path). Call before DeleteNATGateways, which clears status.
func (s *Service) managedClusterNATEIPAllocations() []string {
	picked := pickClusterNATGateway(s.scope.Network().NATGateways, s.scope.KubernetesClusterName())
	nats := s.scope.Network().NATGateways
	out := make([]string, 0, len(nats))
	seen := make(map[string]struct{})
	for _, ngw := range nats {
		if picked != nil && ngw.ID != picked.ID {
			continue
		}
		if ngw.EIPID == "" {
			continue
		}
		if !ngw.Tags.HasOwned(s.scope.Name()) {
			continue
		}
		if _, ok := seen[ngw.EIPID]; ok {
			continue
		}
		seen[ngw.EIPID] = struct{}{}
		out = append(out, ngw.EIPID)
	}
	return out
}

// releaseClusterNATGatewayEIPs releases allocations after DeleteNatGateway(Force=true), which disassociates
// EIPs asynchronously. Avoid UnassociateEipAddress first: repeated calls often return IncorrectEipStatus
// while the EIP is Unassociating (Alibaba documents unbind as async).
func (s *Service) releaseClusterNATGatewayEIPs(allocationIDs []string) error {
	if len(allocationIDs) == 0 {
		s.scope.Network().NATGatewayIPs = nil
		return nil
	}
	s.scope.Info("Releasing EIPs after NAT gateway deletion", "count", len(allocationIDs))

	for _, allocationID := range allocationIDs {
		if err := s.waitForEIPReleasable(allocationID); err != nil {
			return err
		}
		found, err := s.eipAllocationExists(allocationID)
		if err != nil {
			return err
		}
		if !found {
			s.scope.Info("EIP already absent, skipping release", "allocation-id", allocationID)
			continue
		}
		if err := s.releaseEIPWithRetry(allocationID); err != nil {
			if !IsNotFound(err) {
				return errors.Wrapf(err, "releasing EIP %q", allocationID)
			}
		}
		s.scope.Info("Released EIP", "allocation-id", allocationID)
	}

	s.scope.Network().NATGatewayIPs = nil
	return nil
}

func (s *Service) eipAllocationExists(allocationID string) (bool, error) {
	found, _, _, _, err := s.lookupEIPAllocation(allocationID) //nolint:dogsled // only presence and error matter
	return found, err
}

func (s *Service) lookupEIPAllocation(allocationID string) (found bool, status, instanceID, instanceType string, err error) {
	req := &vpcsdk.DescribeEipAddressesRequest{
		RegionId:     tea.String(s.scope.Region()),
		AllocationId: tea.String(allocationID),
		PageSize:     tea.Int32(10),
	}
	resp, err := s.client.DescribeEipAddresses(req)
	if err != nil {
		if IsNotFound(err) {
			return false, "", "", "", nil
		}
		return false, "", "", "", errors.Wrap(err, "DescribeEipAddresses")
	}
	if resp.Body == nil || resp.Body.EipAddresses == nil || len(resp.Body.EipAddresses.EipAddress) == 0 {
		return false, "", "", "", nil
	}
	e := resp.Body.EipAddresses.EipAddress[0]
	if e == nil {
		return false, "", "", "", nil
	}
	return true,
		tea.StringValue(e.Status),
		tea.StringValue(e.InstanceId),
		tea.StringValue(e.InstanceType),
		nil
}

func (s *Service) waitForEIPReleasable(allocationID string) error {
	for attempt := 1; attempt <= eipUnbindPollMaxAttempts; attempt++ {
		found, status, instID, instType, err := s.lookupEIPAllocation(allocationID)
		if err != nil {
			return err
		}
		if !found {
			return nil
		}
		if strings.EqualFold(status, "Available") {
			return nil
		}
		if instID == "" {
			return nil
		}
		// NAT deletion unbinds in the background; do not call UnassociateEipAddress in a tight loop.
		if strings.EqualFold(status, "Unassociating") || strings.EqualFold(instType, "Nat") {
			s.scope.Info("Waiting for EIP unbind after NAT deletion",
				"allocation-id", allocationID, "status", status, "attempt", attempt, "max", eipUnbindPollMaxAttempts)
			time.Sleep(eipUnbindPollInterval)
			continue
		}
		s.scope.Info("EIP associated with another resource; waiting before release",
			"allocation-id", allocationID, "status", status, "instance-type", instType, "instance-id", instID)
		time.Sleep(eipUnbindPollInterval)
	}
	return errors.Errorf("timed out waiting for EIP %q to become releasable (still bound or not Available)", allocationID)
}

func (s *Service) releaseEIPWithRetry(allocationID string) error {
	var lastErr error
	for attempt := 1; attempt <= eipReleaseMaxAttempts; attempt++ {
		err := s.releaseEIP(allocationID)
		if err == nil {
			return nil
		}
		if IsNotFound(err) {
			return nil
		}
		lastErr = err
		code := sdkErrorCode(err)
		if code == "IncorrectEipStatus" || IsRetryable(err) {
			s.scope.Info("EIP release not accepted yet, retrying",
				"allocation-id", allocationID, "attempt", attempt, "max", eipReleaseMaxAttempts, "code", code)
			time.Sleep(eipReleaseInterval)
			continue
		}
		return err
	}
	return errors.Wrapf(lastErr, "releasing EIP %q after %d attempts", allocationID, eipReleaseMaxAttempts)
}

func (s *Service) allocateEIP() (string, string, error) {
	s.scope.Info("Allocating EIP")

	request := &vpcsdk.AllocateEipAddressRequest{
		RegionId:           tea.String(s.scope.Region()),
		Bandwidth:          tea.String("5"),
		InternetChargeType: tea.String("PayByTraffic"),
	}

	eipSpec := s.scope.VPC().EIPAllocation
	if eipSpec != nil {
		if eipSpec.Bandwidth != nil {
			request.Bandwidth = tea.String(tea.ToString(*eipSpec.Bandwidth))
		}
		if eipSpec.InternetChargeType != "" {
			request.InternetChargeType = tea.String(eipSpec.InternetChargeType)
		}
		if eipSpec.ISP != "" {
			request.ISP = tea.String(eipSpec.ISP)
		}
	}

	response, err := s.client.AllocateEipAddress(request)
	if err != nil {
		return "", "", errors.Wrap(err, "allocating EIP")
	}

	allocationID := tea.StringValue(response.Body.AllocationId)
	publicIP := tea.StringValue(response.Body.EipAddress)

	s.scope.Info("Allocated EIP", "allocation-id", allocationID, "public-ip", publicIP)
	return allocationID, publicIP, nil
}

func (s *Service) associateEIP(allocationID, instanceID, instanceType string) error {
	s.scope.Info("Associating EIP", "allocation-id", allocationID, "instance-id", instanceID, "instance-type", instanceType)

	request := &vpcsdk.AssociateEipAddressRequest{
		RegionId:     tea.String(s.scope.Region()),
		AllocationId: tea.String(allocationID),
		InstanceId:   tea.String(instanceID),
		InstanceType: tea.String(instanceType),
	}

	_, err := s.client.AssociateEipAddress(request)
	if err != nil {
		return errors.Wrap(err, "associating EIP")
	}

	return nil
}

func (s *Service) releaseEIP(allocationID string) error {
	s.scope.Info("Releasing EIP", "allocation-id", allocationID)

	request := &vpcsdk.ReleaseEipAddressRequest{
		RegionId:     tea.String(s.scope.Region()),
		AllocationId: tea.String(allocationID),
	}

	_, err := s.client.ReleaseEipAddress(request)
	return err
}
