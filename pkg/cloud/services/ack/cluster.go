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

package ack

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"

	cssdk "github.com/alibabacloud-go/cs-20151215/v7/client"
	"github.com/pkg/errors"

	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"

	ackv1beta2 "sigs.k8s.io/cluster-api-provider-alicloud/v2/controlplane/ack/api/v1beta2"
)

const (
	// ACKClusterStateRunning is the running state of an ACK cluster.
	ACKClusterStateRunning = "running"
	// ACKClusterStateFailed is the failed state.
	ACKClusterStateFailed = "failed"
	// ACKClusterStateDeleting is the deleting state.
	ACKClusterStateDeleting = "deleting"
	// ACKClusterStateDeleted is the deleted state.
	ACKClusterStateDeleted = "deleted"
)

// ReconcileACKCluster creates or updates the ACK cluster.
// It is idempotent: if the cluster already exists it verifies state and returns.
func (s *Service) ReconcileACKCluster(ctx context.Context) error {
	s.scope.Info("Reconciling ACK cluster", "cluster", s.scope.Name())

	mcp := s.scope.AliCloudManagedControlPlane

	// If we already have a cluster ID, describe it to check state.
	if s.scope.ACKClusterID() != "" {
		return s.reconcileExistingCluster(ctx, s.scope.ACKClusterID())
	}

	// No cluster ID yet – create a new one.
	return s.createACKCluster(ctx, mcp)
}

func (s *Service) reconcileExistingCluster(ctx context.Context, clusterID string) error {
	resp, err := s.api.DescribeCluster(clusterID)
	if err != nil {
		if isNotFound(err) {
			// Cluster was deleted externally; clear the ID and re-create.
			s.scope.Info("ACK cluster not found, will re-create", "clusterID", clusterID)
			s.scope.SetACKClusterID("")
			return s.createACKCluster(ctx, s.scope.AliCloudManagedControlPlane)
		}
		return errors.Wrap(err, "describing ACK cluster")
	}

	if resp.Body == nil {
		return errors.New("DescribeClusterDetail returned nil body")
	}

	state := ""
	if resp.Body.State != nil {
		state = *resp.Body.State
	}

	s.scope.Info("ACK cluster state", "clusterID", clusterID, "state", state)

	switch state {
	case ACKClusterStateRunning:
		s.updateStatusFromClusterDetail(resp)
		v1beta1conditions.MarkTrue(s.scope.AliCloudManagedControlPlane, ackv1beta2.ACKControlPlaneReadyCondition)
		s.scope.AliCloudManagedControlPlane.Status.Ready = true
		s.scope.AliCloudManagedControlPlane.Status.Initialized = true
		// Set the CAPI v1beta2 ControlPlane contract field.
		cpInitialized := true
		if s.scope.AliCloudManagedControlPlane.Status.Initialization == nil {
			s.scope.AliCloudManagedControlPlane.Status.Initialization = &ackv1beta2.AliCloudManagedControlPlaneInitializationStatus{}
		}
		s.scope.AliCloudManagedControlPlane.Status.Initialization.ControlPlaneInitialized = &cpInitialized
		externalManaged := true
		s.scope.AliCloudManagedControlPlane.Status.ExternalManagedControlPlane = &externalManaged
	case ACKClusterStateFailed:
		v1beta1conditions.MarkFalse(s.scope.AliCloudManagedControlPlane,
			ackv1beta2.ACKControlPlaneReadyCondition,
			ackv1beta2.ACKClusterFailedReason,
			clusterv1beta1.ConditionSeverityError, "ACK cluster is in failed state")
		return errors.Errorf("ACK cluster %s is in failed state", clusterID)
	default:
		v1beta1conditions.MarkFalse(s.scope.AliCloudManagedControlPlane,
			ackv1beta2.ACKControlPlaneReadyCondition,
			ackv1beta2.ACKClusterNotReadyReason,
			clusterv1beta1.ConditionSeverityInfo, "ACK cluster is in state: %s", state)
	}

	return nil
}

func (s *Service) createACKCluster(ctx context.Context, mcp *ackv1beta2.AliCloudManagedControlPlane) error {
	s.scope.Info("Creating ACK cluster", "cluster", s.scope.Name())

	region := mcp.Spec.Region

	// Build VSwitch IDs from NetworkSpec — prefer ResourceID (cloud ID) over spec.ID.
	// Skip entries with empty IDs (unset clusterctl variables render as "").
	vswitchIDs := make([]*string, 0)
	for _, vs := range s.scope.VSwitches() {
		id := vs.GetResourceID()
		if id == "" {
			id = vs.ID
		}
		if id == "" {
			continue
		}
		id2 := id
		vswitchIDs = append(vswitchIDs, &id2)
	}

	vpcID := s.scope.VPC().ID

	clusterName := s.scope.Name()
	clusterType := string(mcp.Spec.ClusterType)

	// ServiceCIDR is always required. Default to 10.96.0.0/16.
	serviceCIDR := "10.96.0.0/16"
	if mcp.Spec.ServiceCIDR != "" {
		serviceCIDR = mcp.Spec.ServiceCIDR
	}

	req := &cssdk.CreateClusterRequest{
		RegionId:    &region,
		Name:        &clusterName,
		ClusterType: &clusterType,
		Vpcid:       &vpcID,
		VswitchIds:  vswitchIDs,
		ServiceCidr: &serviceCIDR,
	}

	// ContainerCidr (pod CIDR) is only set for Flannel/overlay CNI.
	// For Terway ENI mode (when PodVSwitchIDs is set), pod IPs are allocated
	// directly from the VSwitch subnet — do not pass ContainerCidr.
	if len(mcp.Spec.PodVSwitchIDs) == 0 {
		podCIDR := "192.168.0.0/16"
		if mcp.Spec.PodCIDR != "" {
			podCIDR = mcp.Spec.PodCIDR
		}
		req.ContainerCidr = &podCIDR
	}

	if mcp.Spec.Version != nil {
		req.KubernetesVersion = mcp.Spec.Version
	}

	// Apply endpoint access settings from spec.
	if mcp.Spec.EndpointAccess.Public != nil {
		req.EndpointPublicAccess = mcp.Spec.EndpointAccess.Public
	}

	// kube-proxy forwarding mode (iptables or ipvs).
	if mcp.Spec.ProxyMode != "" {
		pm := string(mcp.Spec.ProxyMode)
		req.ProxyMode = &pm
	}

	// Cluster tags.
	if len(mcp.Spec.Tags) > 0 {
		tags := make([]*cssdk.Tag, 0, len(mcp.Spec.Tags))
		for _, t := range mcp.Spec.Tags {
			k, v := t.Key, t.Value
			tags = append(tags, &cssdk.Tag{Key: &k, Value: &v})
		}
		req.Tags = tags
	}

	// Timezone.
	if mcp.Spec.Timezone != "" {
		tz := mcp.Spec.Timezone
		req.Timezone = &tz
	}

	// Pod VSwitches (required for Terway CNI in ENI multi-IP mode).
	// Filter out empty strings that may result from unset clusterctl variables.
	var validPodVSwitchIDs []string
	for _, id := range mcp.Spec.PodVSwitchIDs {
		if id != "" {
			validPodVSwitchIDs = append(validPodVSwitchIDs, id)
		}
	}
	if len(validPodVSwitchIDs) > 0 {
		podVSwitches := make([]*string, len(validPodVSwitchIDs))
		for i, id := range validPodVSwitchIDs {
			v := id
			podVSwitches[i] = &v
		}
		req.PodVswitchIds = podVSwitches
	}

	// Cluster deletion protection — prevents accidental deletion from console or API.
	if mcp.Spec.DeletionProtection {
		dp := true
		req.DeletionProtection = &dp
	}

	// SLS logging — enables Alibaba Cloud Log Service integration.
	// logging_type="SLS" activates log collection; sls_project_name sets the project.
	if mcp.Spec.SLSLogging != nil && mcp.Spec.SLSLogging.Enabled {
		loggingType := "SLS"
		req.LoggingType = &loggingType
		if mcp.Spec.SLSLogging.ProjectName != "" {
			// AuditLogConfig carries the SLS project name for the cluster.
			projectName := mcp.Spec.SLSLogging.ProjectName
			req.AuditLogConfig = &cssdk.CreateClusterRequestAuditLogConfig{
				SlsProjectName: &projectName,
			}
		}
	}

	// Addons (CNI plugin, etc.).
	if len(mcp.Spec.Addons) > 0 {
		addons := make([]*cssdk.Addon, 0, len(mcp.Spec.Addons))
		for _, a := range mcp.Spec.Addons {
			addon := &cssdk.Addon{}
			name := a.Name
			addon.Name = &name
			if a.Version != "" {
				ver := a.Version
				addon.Version = &ver
			}
			if a.Config != "" {
				cfg := a.Config
				addon.Config = &cfg
			}
			addons = append(addons, addon)
		}
		req.Addons = addons
	}

	v1beta1conditions.MarkFalse(s.scope.AliCloudManagedControlPlane,
		ackv1beta2.ACKControlPlaneReadyCondition,
		ackv1beta2.ACKClusterCreatingReason,
		clusterv1beta1.ConditionSeverityInfo, "Creating ACK cluster")

	clusterID, err := s.api.CreateCluster(req)
	if err != nil {
		return errors.Wrap(err, "creating ACK cluster")
	}

	s.scope.Info("ACK cluster creation initiated", "clusterID", clusterID)
	s.scope.SetACKClusterID(clusterID)

	// Mark as not yet ready - controller will requeue and check state.
	v1beta1conditions.MarkFalse(s.scope.AliCloudManagedControlPlane,
		ackv1beta2.ACKControlPlaneReadyCondition,
		ackv1beta2.ACKClusterNotReadyReason,
		clusterv1beta1.ConditionSeverityInfo, "ACK cluster is being provisioned")

	_ = ctx
	return nil
}

// DeleteACKCluster deletes the ACK cluster.
func (s *Service) DeleteACKCluster(ctx context.Context) error {
	clusterID := s.scope.ACKClusterID()
	if clusterID == "" {
		s.scope.Info("No ACK cluster ID in status, skipping delete")
		return nil
	}

	s.scope.Info("Deleting ACK cluster", "clusterID", clusterID)

	resp, err := s.api.DescribeCluster(clusterID)
	if err != nil {
		if isNotFound(err) {
			s.scope.Info("ACK cluster already deleted", "clusterID", clusterID)
			return nil
		}
		return errors.Wrap(err, "describing ACK cluster before delete")
	}

	if resp.Body != nil && resp.Body.State != nil {
		if *resp.Body.State == ACKClusterStateDeleted || *resp.Body.State == ACKClusterStateDeleting {
			s.scope.Info("ACK cluster is already being deleted", "clusterID", clusterID, "state", *resp.Body.State)
			return nil
		}
	}

	req := &cssdk.DeleteClusterRequest{}
	retainAllResources := false
	req.RetainAllResources = &retainAllResources

	if err := s.api.DeleteCluster(clusterID, req); err != nil {
		if isNotFound(err) {
			return nil
		}
		return errors.Wrap(err, "deleting ACK cluster")
	}

	v1beta1conditions.MarkFalse(s.scope.AliCloudManagedControlPlane,
		ackv1beta2.ACKControlPlaneReadyCondition,
		ackv1beta2.ACKClusterDeletingReason,
		clusterv1beta1.ConditionSeverityInfo, "ACK cluster is being deleted")

	_ = ctx
	return nil
}

// updateStatusFromClusterDetail syncs ACK cluster detail into the control plane status.
func (s *Service) updateStatusFromClusterDetail(resp *cssdk.DescribeClusterDetailResponse) {
	if resp == nil || resp.Body == nil {
		return
	}
	body := resp.Body

	if body.ClusterId != nil {
		s.scope.AliCloudManagedControlPlane.Status.ACKClusterID = *body.ClusterId
	}

	// MasterUrl is a JSON string: {"api_server_endpoint":"https://x.x.x.x:6443", ...}
	// Extract the API server endpoint and set controlPlaneEndpoint.
	if body.MasterUrl != nil && *body.MasterUrl != "" {
		var masterURLMap map[string]string
		if err := json.Unmarshal([]byte(*body.MasterUrl), &masterURLMap); err == nil {
			apiEndpoint := masterURLMap["api_server_endpoint"]
			if apiEndpoint == "" {
				// Some clusters use intranet_api_server_endpoint when public is disabled.
				apiEndpoint = masterURLMap["intranet_api_server_endpoint"]
			}
			if apiEndpoint != "" {
				if u, err := url.Parse(apiEndpoint); err == nil {
					host := u.Hostname()
					portStr := u.Port()
					port := int32(6443)
					if portStr != "" {
						if p, err := strconv.Atoi(portStr); err == nil {
							port = int32(p)
						}
					}
					s.scope.SetControlPlaneEndpoint(clusterv1beta1.APIEndpoint{
						Host: host,
						Port: port,
					})
				}
			}
		}
	}
}
