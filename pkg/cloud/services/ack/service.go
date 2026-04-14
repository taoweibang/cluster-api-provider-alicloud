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

// Package ack implements the ACK (Alibaba Container Service for Kubernetes) service layer.
package ack

import (
	"context"

	cssdk "github.com/alibabacloud-go/cs-20151215/v7/client"
	"github.com/pkg/errors"

	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/scope"
)

// ACKAPI defines the ACK Container Service operations used by CAPALI.
// It wraps the cs-20151215/v7 SDK methods that CAPALI needs for cluster and node pool lifecycle.
type ACKAPI interface {
	// DescribeCluster returns the detail of an ACK cluster by cluster ID.
	DescribeCluster(clusterID string) (*cssdk.DescribeClusterDetailResponse, error)

	// CreateCluster creates a new ACK managed cluster and returns its cluster ID.
	CreateCluster(req *cssdk.CreateClusterRequest) (string, error)

	// DeleteCluster initiates deletion of an ACK cluster.
	DeleteCluster(clusterID string, req *cssdk.DeleteClusterRequest) error

	// GetKubeconfig retrieves the kubeconfig for an ACK cluster.
	GetKubeconfig(clusterID string, privateIP bool) (string, error)

	// DescribeNodePool returns the detail of a node pool.
	DescribeNodePool(clusterID, nodepoolID string) (*cssdk.DescribeClusterNodePoolDetailResponse, error)

	// DescribeNodePools lists all node pools in a cluster.
	DescribeNodePools(clusterID string, nodepoolName string) (*cssdk.DescribeClusterNodePoolsResponse, error)

	// CreateNodePool creates a new node pool and returns its node pool ID.
	CreateNodePool(clusterID string, req *cssdk.CreateClusterNodePoolRequest) (string, error)

	// ModifyNodePool updates a node pool configuration.
	ModifyNodePool(clusterID, nodepoolID string, req *cssdk.ModifyClusterNodePoolRequest) error

	// ScaleNodePool scales an existing node pool.
	ScaleNodePool(clusterID, nodepoolID string, req *cssdk.ScaleClusterNodePoolRequest) error
}

// Service holds the CS SDK client and scope for ACK operations.
// The api field is the ACKAPI interface, which is the Service itself by default,
// but can be replaced with a mock for testing.
type Service struct {
	scope  *scope.ManagedControlPlaneScope
	client *cssdk.Client
	// api delegates SDK calls; defaults to s itself, injectable for testing.
	api ACKAPI
}

// NewService creates a new ACK Service with a CS SDK client for the scope's region.
func NewService(ctx context.Context, s *scope.ManagedControlPlaneScope) (*Service, error) {
	config, err := s.OpenAPIConfig(ctx)
	if err != nil {
		return nil, errors.Wrap(err, "building openapi config for ACK CS")
	}

	client, err := cssdk.NewClient(config)
	if err != nil {
		return nil, errors.Wrap(err, "creating ACK CS SDK client")
	}

	svc := &Service{
		scope:  s,
		client: client,
	}
	svc.api = svc
	return svc, nil
}

// NewServiceWithAPI creates a Service that uses the given ACKAPI (for unit testing).
func NewServiceWithAPI(s *scope.ManagedControlPlaneScope, api ACKAPI) *Service {
	return &Service{
		scope: s,
		api:   api,
	}
}

// DescribeCluster returns the detail of an ACK cluster.
func (s *Service) DescribeCluster(clusterID string) (*cssdk.DescribeClusterDetailResponse, error) {
	return s.client.DescribeClusterDetail(&clusterID)
}

// CreateCluster creates a new ACK managed cluster.
func (s *Service) CreateCluster(req *cssdk.CreateClusterRequest) (string, error) {
	resp, err := s.client.CreateCluster(req)
	if err != nil {
		return "", err
	}
	if resp == nil || resp.Body == nil || resp.Body.ClusterId == nil {
		return "", errors.New("CreateCluster returned nil cluster ID")
	}
	return *resp.Body.ClusterId, nil
}

// DeleteCluster initiates deletion of an ACK cluster.
func (s *Service) DeleteCluster(clusterID string, req *cssdk.DeleteClusterRequest) error {
	_, err := s.client.DeleteCluster(&clusterID, req)
	return err
}

// GetKubeconfig retrieves the kubeconfig for an ACK cluster.
func (s *Service) GetKubeconfig(clusterID string, privateIP bool) (string, error) {
	req := &cssdk.DescribeClusterUserKubeconfigRequest{}
	if privateIP {
		t := true
		req.PrivateIpAddress = &t
	}
	resp, err := s.client.DescribeClusterUserKubeconfig(&clusterID, req)
	if err != nil {
		return "", err
	}
	if resp == nil || resp.Body == nil || resp.Body.Config == nil {
		return "", errors.New("DescribeClusterUserKubeconfig returned nil config")
	}
	return *resp.Body.Config, nil
}

// DescribeNodePool returns the detail of a node pool.
func (s *Service) DescribeNodePool(clusterID, nodepoolID string) (*cssdk.DescribeClusterNodePoolDetailResponse, error) {
	return s.client.DescribeClusterNodePoolDetail(&clusterID, &nodepoolID)
}

// DescribeNodePools lists all node pools in a cluster filtered by name.
func (s *Service) DescribeNodePools(clusterID string, nodepoolName string) (*cssdk.DescribeClusterNodePoolsResponse, error) {
	req := &cssdk.DescribeClusterNodePoolsRequest{}
	if nodepoolName != "" {
		req.NodepoolName = &nodepoolName
	}
	return s.client.DescribeClusterNodePools(&clusterID, req)
}

// CreateNodePool creates a new node pool.
func (s *Service) CreateNodePool(clusterID string, req *cssdk.CreateClusterNodePoolRequest) (string, error) {
	resp, err := s.client.CreateClusterNodePool(&clusterID, req)
	if err != nil {
		return "", err
	}
	if resp == nil || resp.Body == nil || resp.Body.NodepoolId == nil {
		return "", errors.New("CreateClusterNodePool returned nil nodepool ID")
	}
	return *resp.Body.NodepoolId, nil
}

// ModifyNodePool updates a node pool configuration.
func (s *Service) ModifyNodePool(clusterID, nodepoolID string, req *cssdk.ModifyClusterNodePoolRequest) error {
	_, err := s.client.ModifyClusterNodePool(&clusterID, &nodepoolID, req)
	return err
}

// ScaleNodePool scales an existing node pool.
func (s *Service) ScaleNodePool(clusterID, nodepoolID string, req *cssdk.ScaleClusterNodePoolRequest) error {
	_, err := s.client.ScaleClusterNodePool(&clusterID, &nodepoolID, req)
	return err
}
