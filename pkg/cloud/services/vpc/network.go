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

import "github.com/pkg/errors"

// ReconcileNetwork orchestrates VPC -> VSwitch -> RouteTable -> NAT Gateway -> EIP reconciliation.
func (s *Service) ReconcileNetwork() error {
	s.scope.Info("Reconciling network")

	if err := s.ReconcileVPC(); err != nil {
		return errors.Wrap(err, "reconciling VPC")
	}

	if err := s.ReconcileVSwitches(); err != nil {
		return errors.Wrap(err, "reconciling VSwitches")
	}

	if err := s.ReconcileRouteTables(); err != nil {
		return errors.Wrap(err, "reconciling route tables")
	}

	if err := s.ReconcileNATGateways(); err != nil {
		return errors.Wrap(err, "reconciling NAT gateways")
	}

	if err := s.ReconcileEIPs(); err != nil {
		return errors.Wrap(err, "reconciling EIPs")
	}

	if err := s.ReconcileNATEgress(); err != nil {
		return errors.Wrap(err, "reconciling NAT egress (routes and SNAT)")
	}

	s.scope.Info("Network reconciliation complete")
	return nil
}

// DeleteNetwork orchestrates SNAT cleanup -> NAT Gateway (Force) -> EIP release -> VSwitch -> VPC.
// EIP allocation IDs are read from status before NAT deletion clears them. We delete NAT with Force
// first so the cloud disassociates the EIP (per Alibaba API); calling UnassociateEipAddress in a loop
// often hits IncorrectEipStatus while the EIP is asynchronously Unassociating.
func (s *Service) DeleteNetwork() error {
	s.scope.Info("Deleting network")

	if err := s.DeleteNATGatewaySNATEntries(); err != nil {
		return errors.Wrap(err, "deleting NAT gateway SNAT entries")
	}

	natEIPAllocations := s.managedClusterNATEIPAllocations()

	if err := s.DeleteNATGateways(); err != nil {
		return errors.Wrap(err, "deleting NAT gateways")
	}

	if err := s.releaseClusterNATGatewayEIPs(natEIPAllocations); err != nil {
		return errors.Wrap(err, "releasing EIPs")
	}
	s.scope.Network().NATGateways = nil

	if err := s.DeleteVSwitches(); err != nil {
		return errors.Wrap(err, "deleting VSwitches")
	}

	if err := s.DeleteVPC(); err != nil {
		return errors.Wrap(err, "deleting VPC")
	}

	s.scope.Info("Network deletion complete")
	return nil
}
