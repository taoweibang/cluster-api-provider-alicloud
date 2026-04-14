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

package slb

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	slbsdk "github.com/alibabacloud-go/slb-20140515/v4/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/pkg/errors"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/tags"
)

// defaultCLBSpec is the smallest performance CLB tier. Omitting LoadBalancerSpec creates a
// shared-resource CLB, which Alibaba no longer sells (API error ShareSlbHaltSales).
const defaultCLBSpec = "slb.s1.small"

// waitForLoadBalancerDeletion polls until the CLB is gone so VPC-managed security groups can be released.
const (
	loadBalancerDeletionPollInterval = 15 * time.Second
	loadBalancerDeletionPollTimeout  = 8 * time.Minute
)

// ReconcileLoadbalancers ensures the SLB for the control plane API server exists.
func (s *Service) ReconcileLoadbalancers(ctx context.Context) error {
	s.scope.Info("Reconciling load balancers")

	apiSLB := &s.scope.Network().APIServerSLB
	clusterName := s.scope.KubernetesClusterName()
	slbName := fmt.Sprintf("%s-apiserver", clusterName)

	existing, err := s.resolveAPIServerLoadBalancer(ctx, slbName)
	if err != nil {
		return err
	}
	if existing != nil {
		if err := s.applyDescribeToAPIServerSLBStatus(apiSLB, existing, slbName); err != nil {
			return err
		}
		s.reconcileAPIServerSLBOwnershipTags(clusterName, slbName)
		s.scope.Info("SLB already exists", "slb-id", apiSLB.ID)
		return s.reconcileListeners(ctx, apiSLB.ID)
	}

	if apiSLB.IsUnmanaged(s.scope.Name()) {
		return errors.Errorf("unmanaged SLB %q not found", apiSLB.ID)
	}

	slbSpec := s.scope.ControlPlaneLoadBalancer()
	scheme := "internet"
	if slbSpec != nil && slbSpec.Scheme != nil {
		scheme = slbSpec.Scheme.String()
	}

	request := &slbsdk.CreateLoadBalancerRequest{
		RegionId:         tea.String(s.scope.Region()),
		LoadBalancerName: tea.String(slbName),
		AddressType:      tea.String(scheme),
		PayType:          tea.String("PayOnDemand"),
		LoadBalancerSpec: tea.String(defaultCLBSpec),
	}

	if slbSpec != nil && len(slbSpec.VSwitchIDs) > 0 {
		request.VSwitchId = tea.String(slbSpec.VSwitchIDs[0])
	} else if scheme == "intranet" {
		privateVSwitches := s.scope.VSwitches().FilterPrivate()
		if len(privateVSwitches) > 0 {
			request.VSwitchId = tea.String(privateVSwitches[0].GetResourceID())
		}
	}

	// Idempotent create: same ClientToken for this AliCloudCluster must not provision a second CLB
	// when reconciles retry before status lists the SLB id (Alibaba documents 24h idempotency window).
	if acc := s.scope.AliCloudCluster; acc != nil && acc.UID != "" {
		request.ClientToken = tea.String(fmt.Sprintf("capali-%s-apiserver", acc.UID))
	}

	response, err := s.client.CreateLoadBalancer(request)
	if err != nil {
		found, ferr := s.findManagedAPIServerLoadBalancerByName(ctx, slbName)
		if ferr != nil {
			return errors.Wrap(ferr, "after CreateLoadBalancer failure, listing SLB by name")
		}
		if found != nil {
			s.scope.Info("CreateLoadBalancer failed but an SLB with this name exists; adopting (idempotent retry or API race)",
				"error", err, "slb-id", tea.StringValue(found.LoadBalancerId))
			if err := s.applyDescribeToAPIServerSLBStatus(apiSLB, found, slbName); err != nil {
				return err
			}
			s.reconcileAPIServerSLBOwnershipTags(clusterName, slbName)
			return s.reconcileListeners(ctx, apiSLB.ID)
		}
		return errors.Wrap(err, "creating SLB")
	}

	slbID := tea.StringValue(response.Body.LoadBalancerId)
	address := tea.StringValue(response.Body.Address)
	s.scope.Info("Created SLB", "slb-id", slbID, "address", address)

	slbTags := s.desiredAPIServerSLBTags(clusterName, slbName)

	if err := s.tagLoadBalancer(slbID, slbTags); err != nil {
		s.scope.Info("Warning: failed to tag SLB", "error", err)
	}

	apiSLB.ID = slbID
	apiSLB.Name = slbName
	apiSLB.DNSName = address
	apiSLB.Scheme = infrav1.SLBScheme(scheme)
	apiSLB.Tags = slbTags

	if err := s.reconcileListeners(ctx, slbID); err != nil {
		return err
	}

	return nil
}

// DeleteLoadbalancers deletes the managed SLBs.
func (s *Service) DeleteLoadbalancers(ctx context.Context) error {
	s.scope.Info("Deleting load balancers")

	apiSLB := &s.scope.Network().APIServerSLB
	if apiSLB.ID == "" {
		return nil
	}

	if apiSLB.IsUnmanaged(s.scope.Name()) {
		s.scope.Info("Skipping deletion of unmanaged SLB", "slb-id", apiSLB.ID)
		return nil
	}

	s.scope.Info("Deleting SLB", "slb-id", apiSLB.ID)

	request := &slbsdk.DeleteLoadBalancerRequest{
		RegionId:       tea.String(s.scope.Region()),
		LoadBalancerId: tea.String(apiSLB.ID),
	}

	_, err := s.client.DeleteLoadBalancer(request)
	if err != nil {
		if IsNotFound(err) {
			return nil
		}
		return errors.Wrapf(err, "deleting SLB %q", apiSLB.ID)
	}

	s.scope.Info("Deleted SLB", "slb-id", apiSLB.ID)

	deadline := time.Now().Add(loadBalancerDeletionPollTimeout)
	slbID := apiSLB.ID
	for {
		existing, err := s.describeLoadBalancer(slbID)
		if err != nil {
			return err
		}
		if existing == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.Errorf("timed out after %s waiting for SLB %q to be fully removed (VPC security groups may still be attached)",
				loadBalancerDeletionPollTimeout, slbID)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(loadBalancerDeletionPollInterval):
		}
	}
}

// RegisterInstanceWithLoadBalancer registers an ECS instance as a backend server.
func (s *Service) RegisterInstanceWithLoadBalancer(instanceID string) error {
	slbID := s.scope.Network().APIServerSLB.ID
	if slbID == "" {
		return errors.New("API server SLB ID is not set")
	}

	s.scope.Info("Registering instance with SLB", "instance-id", instanceID, "slb-id", slbID)

	type backendServer struct {
		ServerId string `json:"ServerId"`
		Weight   int    `json:"Weight"`
	}

	servers := []backendServer{{ServerId: instanceID, Weight: 100}}
	serversJSON, err := json.Marshal(servers)
	if err != nil {
		return errors.Wrap(err, "marshalling backend servers")
	}

	request := &slbsdk.AddBackendServersRequest{
		RegionId:       tea.String(s.scope.Region()),
		LoadBalancerId: tea.String(slbID),
		BackendServers: tea.String(string(serversJSON)),
	}

	_, err = s.client.AddBackendServers(request)
	if err != nil {
		return errors.Wrapf(err, "registering instance %q with SLB %q", instanceID, slbID)
	}

	s.scope.Info("Registered instance with SLB", "instance-id", instanceID)
	return nil
}

// DeregisterInstanceFromLoadBalancer removes an ECS instance from the backend servers.
func (s *Service) DeregisterInstanceFromLoadBalancer(instanceID string) error {
	slbID := s.scope.Network().APIServerSLB.ID
	if slbID == "" {
		return nil
	}

	s.scope.Info("Deregistering instance from SLB", "instance-id", instanceID, "slb-id", slbID)

	type backendServer struct {
		ServerId string `json:"ServerId"`
	}

	servers := []backendServer{{ServerId: instanceID}}
	serversJSON, err := json.Marshal(servers)
	if err != nil {
		return errors.Wrap(err, "marshalling backend servers")
	}

	request := &slbsdk.RemoveBackendServersRequest{
		RegionId:       tea.String(s.scope.Region()),
		LoadBalancerId: tea.String(slbID),
		BackendServers: tea.String(string(serversJSON)),
	}

	_, err = s.client.RemoveBackendServers(request)
	if err != nil {
		if IsNotFound(err) {
			return nil
		}
		return errors.Wrapf(err, "deregistering instance %q from SLB %q", instanceID, slbID)
	}

	s.scope.Info("Deregistered instance from SLB", "instance-id", instanceID)
	return nil
}

// IsInstanceRegisteredWithLoadBalancer checks if an instance is a backend server on the SLB.
func (s *Service) IsInstanceRegisteredWithLoadBalancer(instanceID string) (bool, error) {
	slbID := s.scope.Network().APIServerSLB.ID
	if slbID == "" {
		return false, nil
	}

	request := &slbsdk.DescribeHealthStatusRequest{
		RegionId:       tea.String(s.scope.Region()),
		LoadBalancerId: tea.String(slbID),
	}

	response, err := s.client.DescribeHealthStatus(request)
	if err != nil {
		return false, errors.Wrapf(err, "describing health status for SLB %q", slbID)
	}

	if response.Body == nil || response.Body.BackendServers == nil {
		return false, nil
	}

	for _, server := range response.Body.BackendServers.BackendServer {
		if tea.StringValue(server.ServerId) == instanceID {
			return true, nil
		}
	}

	return false, nil
}

// resolveAPIServerLoadBalancer returns the CLB for this cluster's API server if it already exists in the cloud.
// It avoids duplicate CreateLoadBalancer calls when status is stale, Describe is briefly empty, or the SLB ID
// was never patched after a successful create.
func (s *Service) resolveAPIServerLoadBalancer(ctx context.Context, slbName string) (*slbsdk.DescribeLoadBalancersResponseBodyLoadBalancersLoadBalancer, error) {
	apiSLB := &s.scope.Network().APIServerSLB
	if apiSLB.ID != "" {
		existing, err := s.describeLoadBalancer(apiSLB.ID)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return existing, nil
		}
		s.scope.Info("SLB ID in status not found in cloud; looking up by name before creating a new SLB",
			"slb-id", apiSLB.ID, "name", slbName)
	}
	return s.findManagedAPIServerLoadBalancerByName(ctx, slbName)
}

func loadBalancerTagsFromDescribe(lb *slbsdk.DescribeLoadBalancersResponseBodyLoadBalancersLoadBalancer) infrav1.Tags {
	out := make(infrav1.Tags)
	if lb == nil || lb.Tags == nil || lb.Tags.Tag == nil {
		return out
	}
	for _, tag := range lb.Tags.Tag {
		if tag == nil {
			continue
		}
		k := tea.StringValue(tag.TagKey)
		v := tea.StringValue(tag.TagValue)
		if k != "" {
			out[k] = v
		}
	}
	return out
}

func (s *Service) applyDescribeToAPIServerSLBStatus(apiSLB *infrav1.SLBStatus, lb *slbsdk.DescribeLoadBalancersResponseBodyLoadBalancersLoadBalancer, slbName string) error {
	if lb == nil {
		return errors.New("load balancer describe result is nil")
	}
	apiSLB.ID = tea.StringValue(lb.LoadBalancerId)
	if name := tea.StringValue(lb.LoadBalancerName); name != "" {
		apiSLB.Name = name
	} else {
		apiSLB.Name = slbName
	}
	apiSLB.DNSName = tea.StringValue(lb.Address)
	if at := tea.StringValue(lb.AddressType); at != "" {
		apiSLB.Scheme = infrav1.SLBScheme(at)
	}
	tags := loadBalancerTagsFromDescribe(lb)
	if len(tags) > 0 {
		apiSLB.Tags = tags
	}
	return nil
}

// findManagedAPIServerLoadBalancerByName lists CLBs by deterministic name (+ VPC when known) and returns ours.
func (s *Service) findManagedAPIServerLoadBalancerByName(ctx context.Context, slbName string) (*slbsdk.DescribeLoadBalancersResponseBodyLoadBalancersLoadBalancer, error) {
	_ = ctx

	clusterName := s.scope.KubernetesClusterName()
	request := &slbsdk.DescribeLoadBalancersRequest{
		RegionId:         tea.String(s.scope.Region()),
		LoadBalancerName: tea.String(slbName),
		PageSize:         tea.Int32(100),
		PageNumber:       tea.Int32(1),
	}
	if vpcID := s.scope.VPC().ID; vpcID != "" {
		request.VpcId = tea.String(vpcID)
	}

	response, err := s.client.DescribeLoadBalancers(request)
	if err != nil {
		return nil, errors.Wrapf(err, "describing SLBs named %q", slbName)
	}
	if response.Body == nil || response.Body.LoadBalancers == nil {
		return nil, nil
	}
	lbs := response.Body.LoadBalancers.LoadBalancer
	if len(lbs) == 0 {
		return nil, nil
	}

	strict := make([]*slbsdk.DescribeLoadBalancersResponseBodyLoadBalancersLoadBalancer, 0, len(lbs))
	for _, lb := range lbs {
		if lb == nil {
			continue
		}
		if tea.StringValue(lb.LoadBalancerName) != slbName {
			continue
		}
		if vpcID := s.scope.VPC().ID; vpcID != "" && tea.StringValue(lb.VpcId) != "" && tea.StringValue(lb.VpcId) != vpcID {
			continue
		}
		tags := loadBalancerTagsFromDescribe(lb)
		if tags.GetRole() != infrav1.APIServerRoleTagValue || !tags.HasOwned(clusterName) {
			continue
		}
		strict = append(strict, lb)
	}
	switch len(strict) {
	case 1:
		return strict[0], nil
	case 0:
		break
	default:
		return nil, errors.Errorf("multiple managed API server SLBs named %q in VPC %q; resolve duplicates in the cloud",
			slbName, s.scope.VPC().ID)
	}

	// Recovery: tags missing (Create just finished, eventual consistency), or duplicate CLBs from concurrent
	// reconciles both calling Create before either status listed the new ID. Prefer a single match by
	// name+VPC; if several, adopt oldest by CreateTimeStamp so we do not create yet another CLB.
	byNameVPC := make([]*slbsdk.DescribeLoadBalancersResponseBodyLoadBalancersLoadBalancer, 0, len(lbs))
	for _, lb := range lbs {
		if lb == nil || tea.StringValue(lb.LoadBalancerName) != slbName {
			continue
		}
		if vpcID := s.scope.VPC().ID; vpcID != "" && tea.StringValue(lb.VpcId) != "" && tea.StringValue(lb.VpcId) != vpcID {
			continue
		}
		byNameVPC = append(byNameVPC, lb)
	}
	if len(byNameVPC) == 0 {
		return nil, nil
	}
	if len(byNameVPC) > 1 {
		s.scope.Info("Multiple CLBs match API server name/VPC; adopting oldest by CreateTimeStamp (possible concurrent reconcile or Describe delay; delete unintended duplicates in cloud)",
			"slb-name", slbName, "vpc-id", s.scope.VPC().ID, "count", len(byNameVPC))
		sort.Slice(byNameVPC, func(i, j int) bool {
			ti, tj := slbCreateUnix(byNameVPC[i]), slbCreateUnix(byNameVPC[j])
			if ti != tj {
				return ti < tj
			}
			return tea.StringValue(byNameVPC[i].LoadBalancerId) < tea.StringValue(byNameVPC[j].LoadBalancerId)
		})
	}
	chosen := byNameVPC[0]
	s.scope.Info("Adopting API server SLB matched by name/VPC without full ownership tags (reconcile will re-apply tags if needed)",
		"slb-id", tea.StringValue(chosen.LoadBalancerId))
	return chosen, nil
}

func slbCreateUnix(lb *slbsdk.DescribeLoadBalancersResponseBodyLoadBalancersLoadBalancer) int64 {
	if lb == nil || lb.CreateTimeStamp == nil {
		return 0
	}
	return tea.Int64Value(lb.CreateTimeStamp)
}

func (s *Service) describeLoadBalancer(slbID string) (*slbsdk.DescribeLoadBalancersResponseBodyLoadBalancersLoadBalancer, error) {
	request := &slbsdk.DescribeLoadBalancersRequest{
		RegionId:       tea.String(s.scope.Region()),
		LoadBalancerId: tea.String(slbID),
	}

	response, err := s.client.DescribeLoadBalancers(request)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, errors.Wrapf(err, "describing SLB %q", slbID)
	}

	if response.Body == nil || response.Body.LoadBalancers == nil ||
		len(response.Body.LoadBalancers.LoadBalancer) == 0 {
		return nil, nil
	}

	return response.Body.LoadBalancers.LoadBalancer[0], nil
}

func (s *Service) desiredAPIServerSLBTags(clusterName, slbName string) infrav1.Tags {
	return tags.Build(tags.BuildParams{
		ClusterName: clusterName,
		Lifecycle:   infrav1.ResourceLifecycleOwned,
		Name:        tea.String(slbName),
		Role:        tea.String(infrav1.APIServerRoleTagValue),
		Additional:  s.scope.AdditionalTags(),
	})
}

// reconcileAPIServerSLBOwnershipTags applies standard CAPALI tags when Describe shows missing or stale tags.
func (s *Service) reconcileAPIServerSLBOwnershipTags(clusterName, slbName string) {
	apiSLB := &s.scope.Network().APIServerSLB
	if apiSLB.ID == "" {
		return
	}
	desired := s.desiredAPIServerSLBTags(clusterName, slbName)
	if len(tags.EnsureTags(apiSLB.Tags, desired)) == 0 {
		return
	}
	if err := s.tagLoadBalancer(apiSLB.ID, desired); err != nil {
		s.scope.Info("Warning: failed to tag SLB", "error", err)
		return
	}
	apiSLB.Tags = desired
}

func (s *Service) tagLoadBalancer(slbID string, desired infrav1.Tags) error {
	type tagItem struct {
		TagKey   string `json:"TagKey"`
		TagValue string `json:"TagValue"`
	}

	items := make([]tagItem, 0, len(desired))
	for k, v := range desired {
		items = append(items, tagItem{TagKey: k, TagValue: v})
	}

	tagsJSON, err := json.Marshal(items)
	if err != nil {
		return errors.Wrap(err, "marshalling tags")
	}

	request := &slbsdk.AddTagsRequest{
		RegionId:       tea.String(s.scope.Region()),
		LoadBalancerId: tea.String(slbID),
		Tags:           tea.String(string(tagsJSON)),
	}

	_, err = s.client.AddTags(request)
	return err
}
