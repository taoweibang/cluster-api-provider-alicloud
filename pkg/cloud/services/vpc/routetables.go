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
)

// ReconcileRouteTables ensures route tables are associated with VSwitches.
func (s *Service) ReconcileRouteTables() error {
	s.scope.Info("Reconciling route tables")

	for _, vsw := range s.scope.VSwitches() {
		if vsw.RouteTableID != nil && *vsw.RouteTableID != "" {
			if err := s.associateRouteTable(*vsw.RouteTableID, vsw.GetResourceID()); err != nil {
				return err
			}
		}
	}

	routeTables, err := s.describeRouteTables()
	if err != nil {
		return err
	}
	s.scope.Network().RouteTables = routeTables

	return nil
}

func (s *Service) associateRouteTable(routeTableID, vswitchID string) error {
	s.scope.Info("Associating route table with VSwitch", "route-table", routeTableID, "vswitch", vswitchID)

	request := &vpcsdk.AssociateRouteTableRequest{
		RegionId:     tea.String(s.scope.Region()),
		RouteTableId: tea.String(routeTableID),
		VSwitchId:    tea.String(vswitchID),
	}

	_, err := s.client.AssociateRouteTable(request)
	if err != nil {
		if sdkErrorCode(err) == "IncorrectRouteTableStatus" || sdkErrorCode(err) == "DuplicateAssociation" {
			s.scope.Info("Route table already associated", "route-table", routeTableID, "vswitch", vswitchID)
			return nil
		}
		return errors.Wrapf(err, "associating route table %q with VSwitch %q", routeTableID, vswitchID)
	}

	return nil
}

func (s *Service) describeRouteTables() ([]infrav1.RouteTable, error) {
	vpcID := s.scope.VPC().ID
	if vpcID == "" {
		return nil, nil
	}

	request := &vpcsdk.DescribeRouteTableListRequest{
		RegionId: tea.String(s.scope.Region()),
		VpcId:    tea.String(vpcID),
	}

	response, err := s.client.DescribeRouteTableList(request)
	if err != nil {
		return nil, errors.Wrap(err, "describing route tables")
	}

	if response.Body == nil || response.Body.RouterTableList == nil {
		return nil, nil
	}

	rows := response.Body.RouterTableList.RouterTableListType
	tables := make([]infrav1.RouteTable, 0, len(rows))
	for _, rt := range rows {
		table := infrav1.RouteTable{
			ID:    tea.StringValue(rt.RouteTableId),
			VPCID: tea.StringValue(rt.VpcId),
			Type:  tea.StringValue(rt.RouteTableType),
		}
		tables = append(tables, table)
	}

	return tables, nil
}
