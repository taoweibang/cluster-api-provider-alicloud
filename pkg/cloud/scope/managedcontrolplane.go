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

	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util/patch"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	ackv1beta2 "sigs.k8s.io/cluster-api-provider-alicloud/v2/controlplane/ack/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/identity"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/logger"
)

// ManagedControlPlaneScopeParams defines the input parameters for creating a new ManagedControlPlaneScope.
type ManagedControlPlaneScopeParams struct {
	Client                      client.Client
	Logger                      logger.Wrapper
	Cluster                     *clusterv1.Cluster
	AliCloudManagedControlPlane *ackv1beta2.AliCloudManagedControlPlane
	ControllerName              string
}

// ManagedControlPlaneScope defines the scope for an ACK managed control plane reconciler.
type ManagedControlPlaneScope struct {
	logger.Wrapper
	client      client.Client
	patchHelper *patch.Helper

	Cluster                     *clusterv1.Cluster
	AliCloudManagedControlPlane *ackv1beta2.AliCloudManagedControlPlane
	controllerName              string
	aliCloudClients             *cloud.AliCloudClients

	openAPICfgMu    sync.Mutex
	resolvedOpenAPI *openapi.Config
	resolveErr      error
	resolveDone     bool
}

// NewManagedControlPlaneScope creates a new ManagedControlPlaneScope.
func NewManagedControlPlaneScope(params ManagedControlPlaneScopeParams) (*ManagedControlPlaneScope, error) {
	if params.Cluster == nil {
		return nil, errors.New("failed to generate new scope from nil Cluster")
	}
	if params.AliCloudManagedControlPlane == nil {
		return nil, errors.New("failed to generate new scope from nil AliCloudManagedControlPlane")
	}

	helper, err := patch.NewHelper(params.AliCloudManagedControlPlane, params.Client)
	if err != nil {
		return nil, errors.Wrap(err, "failed to init patch helper")
	}

	clients, err := sessionForRegion(params.AliCloudManagedControlPlane.Spec.Region)
	if err != nil {
		return nil, errors.Wrap(err, "failed to create AliCloud session")
	}

	return &ManagedControlPlaneScope{
		Wrapper:                     params.Logger,
		client:                      params.Client,
		patchHelper:                 helper,
		Cluster:                     params.Cluster,
		AliCloudManagedControlPlane: params.AliCloudManagedControlPlane,
		controllerName:              params.ControllerName,
		aliCloudClients:             clients,
	}, nil
}

// Name returns the CAPI cluster name.
func (s *ManagedControlPlaneScope) Name() string {
	return s.Cluster.Name
}

// Namespace returns the cluster namespace.
func (s *ManagedControlPlaneScope) Namespace() string {
	return s.Cluster.Namespace
}

// Region returns the ACK cluster region.
func (s *ManagedControlPlaneScope) Region() string {
	return s.AliCloudManagedControlPlane.Spec.Region
}

// ControllerName returns the name of the controller that created the scope.
func (s *ManagedControlPlaneScope) ControllerName() string {
	return s.controllerName
}

// InfraClusterName returns the name of the AliCloudManagedControlPlane.
func (s *ManagedControlPlaneScope) InfraClusterName() string {
	return s.AliCloudManagedControlPlane.Name
}

// KubernetesClusterName returns the name of the Kubernetes cluster.
func (s *ManagedControlPlaneScope) KubernetesClusterName() string {
	return s.Cluster.Name
}

// ClusterObj returns the CAPI Cluster object.
func (s *ManagedControlPlaneScope) ClusterObj() *clusterv1.Cluster {
	return s.Cluster
}

// InfraCluster returns the AliCloudManagedControlPlane as a ClusterObject.
func (s *ManagedControlPlaneScope) InfraCluster() cloud.ClusterObject {
	return s.AliCloudManagedControlPlane
}

// IdentityRef returns the identity reference from the AliCloudManagedControlPlane spec.
func (s *ManagedControlPlaneScope) IdentityRef() *infrav1.AliCloudIdentityReference {
	return s.AliCloudManagedControlPlane.Spec.IdentityRef
}

// VPC returns the cluster VPC spec.
func (s *ManagedControlPlaneScope) VPC() *infrav1.VPCSpec {
	return &s.AliCloudManagedControlPlane.Spec.NetworkSpec.VPC
}

// VSwitches returns the cluster VSwitches.
func (s *ManagedControlPlaneScope) VSwitches() infrav1.VSwitches {
	return s.AliCloudManagedControlPlane.Spec.NetworkSpec.VSwitches
}

// SetVSwitches sets the cluster VSwitches.
func (s *ManagedControlPlaneScope) SetVSwitches(vswitches infrav1.VSwitches) {
	s.AliCloudManagedControlPlane.Spec.NetworkSpec.VSwitches = vswitches
}

// Network returns the cluster network status.
func (s *ManagedControlPlaneScope) Network() *infrav1.NetworkStatus {
	return &s.AliCloudManagedControlPlane.Status.Network
}

// AdditionalTags returns additional tags from the control plane spec.
func (s *ManagedControlPlaneScope) AdditionalTags() infrav1.Tags {
	tags := make(infrav1.Tags)
	for k, v := range s.AliCloudManagedControlPlane.Spec.AdditionalTags {
		tags[k] = v
	}
	return tags
}

// APIServerPort returns the API server port (default 6443).
func (s *ManagedControlPlaneScope) APIServerPort() int32 {
	if s.Cluster.Spec.ClusterNetwork.APIServerPort != 0 {
		return s.Cluster.Spec.ClusterNetwork.APIServerPort
	}
	return int32(infrav1.DefaultAPIServerPort)
}

// SecurityGroupOverrides returns the security group overrides.
func (s *ManagedControlPlaneScope) SecurityGroupOverrides() map[infrav1.SecurityGroupRole]string {
	return s.AliCloudManagedControlPlane.Spec.NetworkSpec.SecurityGroupOverrides
}

// SetFailureDomain adds or updates a failure domain on the control plane status.
func (s *ManagedControlPlaneScope) SetFailureDomain(id string, spec clusterv1.FailureDomain) {
	fd := clusterv1.FailureDomain{
		Name:         id,
		ControlPlane: spec.ControlPlane,
		Attributes:   spec.Attributes,
	}
	domains := s.AliCloudManagedControlPlane.Status.FailureDomains
	for i := range domains {
		if domains[i].Name == id {
			domains[i] = fd
			s.AliCloudManagedControlPlane.Status.FailureDomains = domains
			return
		}
	}
	s.AliCloudManagedControlPlane.Status.FailureDomains = append(domains, fd)
}

// ACKClusterID returns the ACK cluster ID from the spec (if pre-existing) or status.
func (s *ManagedControlPlaneScope) ACKClusterID() string {
	if s.AliCloudManagedControlPlane.Spec.ACKClusterID != "" {
		return s.AliCloudManagedControlPlane.Spec.ACKClusterID
	}
	return s.AliCloudManagedControlPlane.Status.ACKClusterID
}

// SetACKClusterID sets the ACK cluster ID in the status.
func (s *ManagedControlPlaneScope) SetACKClusterID(id string) {
	s.AliCloudManagedControlPlane.Status.ACKClusterID = id
}

// ControlPlaneEndpoint returns the API endpoint of the ACK cluster.
func (s *ManagedControlPlaneScope) ControlPlaneEndpoint() clusterv1beta1.APIEndpoint {
	return s.AliCloudManagedControlPlane.Spec.ControlPlaneEndpoint
}

// SetControlPlaneEndpoint sets the API endpoint of the ACK cluster.
func (s *ManagedControlPlaneScope) SetControlPlaneEndpoint(ep clusterv1beta1.APIEndpoint) {
	s.AliCloudManagedControlPlane.Spec.ControlPlaneEndpoint = ep
}

// OpenAPIConfig resolves and caches AliCloud OpenAPI credentials.
func (s *ManagedControlPlaneScope) OpenAPIConfig(ctx context.Context) (*openapi.Config, error) {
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

// AliCloudClients returns the AliCloud SDK clients.
func (s *ManagedControlPlaneScope) AliCloudClients() *cloud.AliCloudClients {
	return s.aliCloudClients
}

// ListOptionsLabelSelector returns a ListOptions with a label selector for the cluster name.
func (s *ManagedControlPlaneScope) ListOptionsLabelSelector() client.ListOption {
	return client.MatchingLabels(map[string]string{
		clusterv1.ClusterNameLabel: s.Cluster.Name,
	})
}

// PatchObject persists the AliCloudManagedControlPlane configuration and status.
func (s *ManagedControlPlaneScope) PatchObject() error {
	return s.patchHelper.Patch(
		context.TODO(),
		s.AliCloudManagedControlPlane,
	)
}

// Close closes the current scope persisting the control plane configuration and status.
func (s *ManagedControlPlaneScope) Close() error {
	err := s.PatchObject()
	if apierrors.IsNotFound(err) {
		return nil
	}
	return err
}
