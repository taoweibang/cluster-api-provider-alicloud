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

package scope

import (
	"context"
	"sync"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/pkg/errors"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util/patch"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/identity"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/logger"
)

// ClusterScopeParams defines the input parameters used to create a new scope.
type ClusterScopeParams struct {
	Client          client.Client
	Logger          logger.Wrapper
	Cluster         *clusterv1.Cluster
	AliCloudCluster *infrav1.AliCloudCluster
	ControllerName  string
}

// ClusterScope defines the basic context for an actuator to operate upon.
type ClusterScope struct {
	logger.Wrapper
	client      client.Client
	patchHelper *patch.Helper

	Cluster         *clusterv1.Cluster
	AliCloudCluster *infrav1.AliCloudCluster
	controllerName  string
	aliCloudClients *cloud.AliCloudClients

	openAPICfgMu    sync.Mutex
	resolvedOpenAPI *openapi.Config
	resolveErr      error
	resolveDone     bool
}

// NewClusterScope creates a new ClusterScope.
func NewClusterScope(params ClusterScopeParams) (*ClusterScope, error) {
	if params.Cluster == nil {
		return nil, errors.New("failed to generate new scope from nil Cluster")
	}
	if params.AliCloudCluster == nil {
		return nil, errors.New("failed to generate new scope from nil AliCloudCluster")
	}

	helper, err := patch.NewHelper(params.AliCloudCluster, params.Client)
	if err != nil {
		return nil, errors.Wrap(err, "failed to init patch helper")
	}

	clients, err := sessionForRegion(params.AliCloudCluster.Spec.Region)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create AliCloud session")
	}

	return &ClusterScope{
		Wrapper:         params.Logger,
		client:          params.Client,
		patchHelper:     helper,
		Cluster:         params.Cluster,
		AliCloudCluster: params.AliCloudCluster,
		controllerName:  params.ControllerName,
		aliCloudClients: clients,
	}, nil
}

// Name returns the CAPI cluster name.
func (s *ClusterScope) Name() string {
	return s.Cluster.Name
}

// Namespace returns the cluster namespace.
func (s *ClusterScope) Namespace() string {
	return s.Cluster.Namespace
}

// Region returns the cluster region.
func (s *ClusterScope) Region() string {
	return s.AliCloudCluster.Spec.Region
}

// ControllerName returns the name of the controller that created the scope.
func (s *ClusterScope) ControllerName() string {
	return s.controllerName
}

// Network returns the cluster network spec.
func (s *ClusterScope) Network() *infrav1.NetworkStatus {
	return &s.AliCloudCluster.Status.Network
}

// VPC returns the cluster VPC spec.
func (s *ClusterScope) VPC() *infrav1.VPCSpec {
	return &s.AliCloudCluster.Spec.NetworkSpec.VPC
}

// VSwitches returns the cluster VSwitches.
func (s *ClusterScope) VSwitches() infrav1.VSwitches {
	return s.AliCloudCluster.Spec.NetworkSpec.VSwitches
}

// SetVSwitches sets the cluster VSwitches.
func (s *ClusterScope) SetVSwitches(vswitches infrav1.VSwitches) {
	s.AliCloudCluster.Spec.NetworkSpec.VSwitches = vswitches
}

// Bastion returns the bastion configuration.
func (s *ClusterScope) Bastion() *infrav1.Bastion {
	return &s.AliCloudCluster.Spec.Bastion
}

// SetBastionInstance sets the bastion instance status.
func (s *ClusterScope) SetBastionInstance(instance *infrav1.Instance) {
	s.AliCloudCluster.Status.Bastion = instance
}

// ControlPlaneLoadBalancer returns the SLB spec.
func (s *ClusterScope) ControlPlaneLoadBalancer() *infrav1.AliCloudSLBSpec {
	return s.AliCloudCluster.Spec.ControlPlaneLoadBalancer
}

// APIServerPort returns the API server port.
func (s *ClusterScope) APIServerPort() int32 {
	if s.Cluster.Spec.ClusterNetwork.APIServerPort != 0 {
		return s.Cluster.Spec.ClusterNetwork.APIServerPort
	}
	return int32(infrav1.DefaultAPIServerPort)
}

// AdditionalTags returns the cluster additional tags.
func (s *ClusterScope) AdditionalTags() infrav1.Tags {
	tags := make(infrav1.Tags)
	if s.AliCloudCluster.Spec.AdditionalTags != nil {
		for k, v := range s.AliCloudCluster.Spec.AdditionalTags {
			tags[k] = v
		}
	}
	return tags
}

// SetFailureDomain sets the infrastructure provider failure domain.
func (s *ClusterScope) SetFailureDomain(id string, spec clusterv1.FailureDomain) {
	fd := clusterv1.FailureDomain{
		Name:         id,
		ControlPlane: spec.ControlPlane,
		Attributes:   spec.Attributes,
	}
	domains := s.AliCloudCluster.Status.FailureDomains
	for i := range domains {
		if domains[i].Name == id {
			domains[i] = fd
			s.AliCloudCluster.Status.FailureDomains = domains
			return
		}
	}
	s.AliCloudCluster.Status.FailureDomains = append(domains, fd)
}

// IdentityRef returns the cluster identity reference.
func (s *ClusterScope) IdentityRef() *infrav1.AliCloudIdentityReference {
	return s.AliCloudCluster.Spec.IdentityRef
}

// OpenAPIConfig resolves and caches AliCloud OpenAPI credentials for this cluster (CAPA-style identityRef).
func (s *ClusterScope) OpenAPIConfig(ctx context.Context) (*openapi.Config, error) {
	s.openAPICfgMu.Lock()
	defer s.openAPICfgMu.Unlock()
	if s.resolveDone {
		return s.resolvedOpenAPI, s.resolveErr
	}
	cfg, err := identity.ResolveOpenAPIConfig(ctx, s.client, s, s.Region())
	s.resolvedOpenAPI = cfg
	s.resolveErr = err
	s.resolveDone = true
	return cfg, err
}

// KeyPairName returns the SSH key pair name.
func (s *ClusterScope) KeyPairName() *string {
	return s.AliCloudCluster.Spec.KeyPairName
}

// SecurityGroupOverrides returns the security group overrides.
func (s *ClusterScope) SecurityGroupOverrides() map[infrav1.SecurityGroupRole]string {
	return s.AliCloudCluster.Spec.NetworkSpec.SecurityGroupOverrides
}

// PatchObject persists the cluster configuration and status.
func (s *ClusterScope) PatchObject() error {
	return s.patchHelper.Patch(
		context.TODO(),
		s.AliCloudCluster,
	)
}

// Close closes the current scope persisting the cluster configuration and status.
func (s *ClusterScope) Close() error {
	err := s.PatchObject()
	if apierrors.IsNotFound(err) {
		// Common when the last finalizer was removed and the object was deleted before this patch
		// (e.g. rapid requeue or another writer).
		return nil
	}
	return err
}

// KubernetesClusterName returns the name of the Kubernetes cluster.
func (s *ClusterScope) KubernetesClusterName() string {
	return s.Cluster.Name
}

// InfraClusterName returns the AliCloud infrastructure cluster name.
func (s *ClusterScope) InfraClusterName() string {
	return s.AliCloudCluster.Name
}

// AliCloudClients returns the AliCloud SDK clients.
func (s *ClusterScope) AliCloudClients() *cloud.AliCloudClients {
	return s.aliCloudClients
}

// InfraCluster returns the AliCloud infrastructure cluster as a ClusterObject.
func (s *ClusterScope) InfraCluster() cloud.ClusterObject {
	return s.AliCloudCluster
}

// ClusterObj returns the CAPI cluster object.
func (s *ClusterScope) ClusterObj() *clusterv1.Cluster {
	return s.Cluster
}

// ListOptionsLabelSelector returns a ListOptions with a label selector for the cluster name.
func (s *ClusterScope) ListOptionsLabelSelector() client.ListOption {
	return client.MatchingLabels(map[string]string{
		clusterv1.ClusterNameLabel: s.Cluster.Name,
	})
}
