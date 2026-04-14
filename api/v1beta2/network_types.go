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

package v1beta2

import (
	"fmt"
	"sort"
	"strings"
)

const (
	// DefaultAPIServerPort defines the API server port when defining an SLB.
	DefaultAPIServerPort = 6443
	// DefaultAPIServerPortString defines the API server port as a string.
	DefaultAPIServerPortString = "6443"
	// DefaultAPIServerHealthCheckPath the API server health check path.
	DefaultAPIServerHealthCheckPath = "/readyz"
	// DefaultAPIServerHealthCheckIntervalSec the API server health check interval in seconds.
	DefaultAPIServerHealthCheckIntervalSec = 10
	// DefaultAPIServerHealthCheckTimeoutSec the API server health check timeout in seconds.
	DefaultAPIServerHealthCheckTimeoutSec = 5
	// DefaultAPIServerHealthThresholdCount the health check threshold count.
	DefaultAPIServerHealthThresholdCount = 3
	// DefaultAPIServerUnhealthThresholdCount the unhealthy check threshold count.
	DefaultAPIServerUnhealthThresholdCount = 3
)

// NetworkSpec encapsulates AliCloud networking configuration.
type NetworkSpec struct {
	// VPC configuration for the cluster.
	// +optional
	VPC VPCSpec `json:"vpc,omitempty"`

	// VSwitches configuration for the cluster. Maps to AWS Subnets.
	// +optional
	VSwitches VSwitches `json:"vswitches,omitempty"`

	// CNI configuration.
	// +optional
	CNI *CNISpec `json:"cni,omitempty"`

	// SecurityGroupOverrides allows specifying existing security groups by role.
	// +optional
	SecurityGroupOverrides map[SecurityGroupRole]string `json:"securityGroupOverrides,omitempty"`

	// AdditionalControlPlaneIngressRules is an optional set of ingress rules to add to the control plane.
	// +optional
	AdditionalControlPlaneIngressRules []IngressRule `json:"additionalControlPlaneIngressRules,omitempty"`

	// AdditionalNodeIngressRules is an optional set of ingress rules to add to every node.
	// +optional
	AdditionalNodeIngressRules []IngressRule `json:"additionalNodeIngressRules,omitempty"`

	// NodePortIngressRuleCidrBlocks is an optional set of CIDR blocks to allow traffic to nodes' NodePort services.
	// If none are specified, all IPs are allowed to connect.
	// +optional
	NodePortIngressRuleCidrBlocks CidrBlocks `json:"nodePortIngressRuleCidrBlocks,omitempty"`
}

// VPCSpec configures an AliCloud VPC.
type VPCSpec struct {
	// ID is the VPC ID. If left empty, a new VPC will be created.
	// +optional
	ID string `json:"id,omitempty"`

	// CIDRBlock is the CIDR block for the VPC. Defaults to 10.0.0.0/16.
	// +optional
	CIDRBlock string `json:"cidrBlock,omitempty"`

	// SecondaryCIDRBlocks are additional CIDR blocks to be associated with the VPC.
	// Useful for CNI pod network separation (e.g. Terway ENI mode).
	// +optional
	SecondaryCIDRBlocks []string `json:"secondaryCidrBlocks,omitempty"`

	// Tags is a collection of tags on the VPC.
	// +optional
	Tags Tags `json:"tags,omitempty"`

	// AvailabilityZoneUsageLimit specifies the maximum number of availability zones
	// that should be used when automatically creating VSwitches. Defaults to 3.
	// +kubebuilder:default=3
	// +kubebuilder:validation:Minimum=1
	// +optional
	AvailabilityZoneUsageLimit *int `json:"availabilityZoneUsageLimit,omitempty"`

	// AvailabilityZoneSelection specifies how AZs should be selected if there are more AZs
	// than specified by AvailabilityZoneUsageLimit. Ordered selects alphabetically, Random randomly.
	// +kubebuilder:default=Ordered
	// +kubebuilder:validation:Enum=Ordered;Random
	// +optional
	AvailabilityZoneSelection *AZSelectionScheme `json:"availabilityZoneSelection,omitempty"`

	// VSwitchSchema specifies how CIDRBlock should be divided on VSwitches depending
	// on the number of AZs. PreferPrivate allocates more VSwitches to private subnets.
	// +kubebuilder:default=PreferPrivate
	// +kubebuilder:validation:Enum=PreferPrivate;PreferPublic
	// +optional
	VSwitchSchema *VSwitchSchemaType `json:"vswitchSchema,omitempty"`

	// VRouterID is the ID of the VRouter associated with the VPC.
	// This is automatically created when a VPC is created. READ ONLY.
	// +optional
	VRouterID *string `json:"vrouterId,omitempty"`

	// NATGateway configures the NAT gateway for the VPC.
	// If unset, a NAT gateway will be created with default settings for managed VPCs.
	// +optional
	NATGateway *NATGatewaySpec `json:"natGateway,omitempty"`

	// EIPAllocation configures how Elastic IP addresses are allocated for
	// NAT gateways and SLBs in this VPC.
	// +optional
	EIPAllocation *EIPSpec `json:"eipAllocation,omitempty"`

	// EmptyDefaultSecurityGroupRules specifies whether the default VPC security group's
	// ingress and egress rules should be removed. The default security group allows all
	// intra-group traffic and is a potential attack surface.
	// NOTE: This only applies when the VPC is managed by the controller.
	// +optional
	EmptyDefaultSecurityGroupRules bool `json:"emptyDefaultSecurityGroupRules,omitempty"`
}

// String returns a string representation of the VPC.
func (v *VPCSpec) String() string {
	return fmt.Sprintf("id=%s", v.ID)
}

// IsUnmanaged returns true if the VPC is unmanaged (pre-existing).
func (v *VPCSpec) IsUnmanaged(clusterName string) bool {
	return v.ID != "" && !v.Tags.HasOwned(clusterName)
}

// IsManaged returns true if the VPC is managed by the provider.
func (v *VPCSpec) IsManaged(clusterName string) bool {
	return !v.IsUnmanaged(clusterName)
}

// VSwitchSchemaType specifies how VSwitches should be divided in the VPC.
type VSwitchSchemaType string

var (
	// VSwitchSchemaPreferPrivate allocates more VSwitches to private subnets.
	VSwitchSchemaPreferPrivate = VSwitchSchemaType("PreferPrivate")
	// VSwitchSchemaPreferPublic allocates more VSwitches to public subnets.
	VSwitchSchemaPreferPublic = VSwitchSchemaType("PreferPublic")
)

// VSwitchSpec configures an AliCloud VSwitch (maps to AWS Subnet).
type VSwitchSpec struct {
	// ID defines a unique identifier to reference this VSwitch.
	// When the VPC is managed and you'd like the provider to create a VSwitch,
	// the id can be set to any placeholder value that does not start with `vsw-`;
	// upon creation, the actual VSwitch ID will be populated in ResourceID.
	ID string `json:"id"`

	// ResourceID is the VSwitch identifier from AliCloud, READ ONLY.
	// This field is populated when the provider manages the VSwitch.
	// +optional
	ResourceID string `json:"resourceID,omitempty"`

	// CIDRBlock is the CIDR block for the VSwitch.
	CIDRBlock string `json:"cidrBlock,omitempty"`

	// ZoneID is the availability zone for the VSwitch.
	ZoneID string `json:"zoneID,omitempty"`

	// IsPublic defines whether the VSwitch has internet access (via NAT gateway).
	// +optional
	IsPublic bool `json:"isPublic,omitempty"`

	// RouteTableID is the route table associated with this VSwitch.
	// +optional
	RouteTableID *string `json:"routeTableID,omitempty"`

	// NATGatewayID is the NAT gateway associated with this VSwitch (public VSwitches only).
	// Ignored unless the VSwitch is managed by the provider, in which case this is set
	// on the public VSwitch where the NAT gateway resides. It is then used to determine
	// routes for private VSwitches in the same AZ.
	// +optional
	NATGatewayID *string `json:"natGatewayID,omitempty"`

	// Tags is a collection of tags on the VSwitch.
	// +optional
	Tags Tags `json:"tags,omitempty"`

	// Description is a human-readable description of the VSwitch.
	// +kubebuilder:validation:MaxLength=256
	// +optional
	Description string `json:"description,omitempty"`

	// IPv6CIDRBlock is the IPv6 CIDR block for the VSwitch.
	// A VSwitch can have both an IPv4 and an IPv6 address.
	// +optional
	IPv6CIDRBlock string `json:"ipv6CidrBlock,omitempty"`
}

// GetResourceID returns the identifier for this VSwitch.
// If the VSwitch was not yet created or reconciled, it returns the VSwitch ID.
func (v *VSwitchSpec) GetResourceID() string {
	if v.ResourceID != "" {
		return v.ResourceID
	}
	return v.ID
}

// String returns a string representation of the VSwitch.
func (v *VSwitchSpec) String() string {
	return fmt.Sprintf("id=%s/zone=%s/public=%v", v.GetResourceID(), v.ZoneID, v.IsPublic)
}

// VSwitches is a slice of VSwitch configurations.
// +listType=map
// +listMapKey=id
type VSwitches []VSwitchSpec

// ToMap returns a map from id to VSwitch.
func (v VSwitches) ToMap() map[string]*VSwitchSpec {
	res := make(map[string]*VSwitchSpec)
	for i := range v {
		x := v[i]
		res[x.GetResourceID()] = &x
	}
	return res
}

// IDs returns a slice of the VSwitch IDs.
func (v VSwitches) IDs() []string {
	res := []string{}
	for _, vs := range v {
		res = append(res, vs.GetResourceID())
	}
	return res
}

// FindByID returns a VSwitch by its ID.
func (v VSwitches) FindByID(id string) *VSwitchSpec {
	for i := range v {
		if v[i].GetResourceID() == id {
			return &v[i]
		}
	}
	return nil
}

// FindEqual returns a VSwitch spec that is equal to the one passed in.
// Two VSwitches are equal if their ID is equal or if they share the same CIDR block.
func (v VSwitches) FindEqual(spec *VSwitchSpec) *VSwitchSpec {
	for i := range v {
		x := &(v[i])
		if (spec.GetResourceID() != "" && x.GetResourceID() == spec.GetResourceID()) ||
			(spec.CIDRBlock != "" && spec.CIDRBlock == x.CIDRBlock) {
			return x
		}
	}
	return nil
}

// FilterPrivate returns private VSwitches.
func (v VSwitches) FilterPrivate() VSwitches {
	var res VSwitches
	for _, vs := range v {
		if !vs.IsPublic {
			res = append(res, vs)
		}
	}
	return res
}

// FilterPublic returns public VSwitches.
func (v VSwitches) FilterPublic() VSwitches {
	var res VSwitches
	for _, vs := range v {
		if vs.IsPublic {
			res = append(res, vs)
		}
	}
	return res
}

// FilterByZone returns VSwitches in the specified availability zone.
func (v VSwitches) FilterByZone(zone string) VSwitches {
	var res VSwitches
	for _, vs := range v {
		if vs.ZoneID == zone {
			res = append(res, vs)
		}
	}
	return res
}

// FilterNonCni returns VSwitches that are NOT intended for usage with the CNI pod network
// (i.e. do NOT have the secondary association tag).
func (v VSwitches) FilterNonCni() VSwitches {
	var res VSwitches
	for _, vs := range v {
		if vs.Tags[NameAliCloudVSwitchAssociation] != SecondaryVSwitchTagValue {
			res = append(res, vs)
		}
	}
	return res
}

// HasPublicVSwitch returns true if there is at least one public VSwitch.
func (v VSwitches) HasPublicVSwitch() bool {
	for _, vs := range v {
		if vs.IsPublic {
			return true
		}
	}
	return false
}

// GetUniqueZones returns a slice of unique zone IDs across all VSwitches.
func (v VSwitches) GetUniqueZones() []string {
	seen := make(map[string]bool)
	var zones []string
	for _, vs := range v {
		if len(vs.ZoneID) > 0 && !seen[vs.ZoneID] {
			seen[vs.ZoneID] = true
			zones = append(zones, vs.ZoneID)
		}
	}
	return zones
}

// NetworkStatus encapsulates AliCloud networking resources status.
type NetworkStatus struct {
	// SecurityGroups is a map from role to security group.
	SecurityGroups map[SecurityGroupRole]SecurityGroup `json:"securityGroups,omitempty"`

	// APIServerSLB is the Kubernetes API server load balancer.
	APIServerSLB SLBStatus `json:"apiServerSLB,omitempty"`

	// SecondaryAPIServerSLB is the secondary Kubernetes API server load balancer.
	// +optional
	SecondaryAPIServerSLB *SLBStatus `json:"secondaryAPIServerSLB,omitempty"`

	// NATGatewayIPs contains the public IPs of the NAT Gateways.
	NATGatewayIPs []string `json:"natGatewayIPs,omitempty"`

	// NATGateways contains the observed state of the NAT gateways.
	// +optional
	NATGateways []NATGatewayStatus `json:"natGateways,omitempty"`

	// RouteTables contains the route tables associated with the VPC.
	// +optional
	RouteTables []RouteTable `json:"routeTables,omitempty"`
}

// SLBScheme defines the scheme of a load balancer.
type SLBScheme string

var (
	// SLBSchemeInternet defines an internet-facing SLB scheme.
	SLBSchemeInternet = SLBScheme("internet")
	// SLBSchemeIntranet defines an intranet-only SLB scheme.
	SLBSchemeIntranet = SLBScheme("intranet")
)

func (s SLBScheme) String() string {
	return string(s)
}

// Equals returns true if two SLBScheme are equal.
func (s SLBScheme) Equals(other *SLBScheme) bool {
	if other == nil {
		return false
	}
	return s == *other
}

// SLBProtocol defines listener protocols for an SLB.
type SLBProtocol string

var (
	// SLBProtocolTCP represents the TCP protocol.
	SLBProtocolTCP = SLBProtocol("tcp")
	// SLBProtocolUDP represents the UDP protocol.
	SLBProtocolUDP = SLBProtocol("udp")
	// SLBProtocolHTTP represents the HTTP protocol.
	SLBProtocolHTTP = SLBProtocol("http")
	// SLBProtocolHTTPS represents the HTTPS protocol.
	SLBProtocolHTTPS = SLBProtocol("https")
)

func (s SLBProtocol) String() string {
	return string(s)
}

// AliCloudSLBSpec defines the desired state of an AliCloud SLB (Classic Load Balancer).
type AliCloudSLBSpec struct {
	// Name sets the name of the SLB. Must be unique within the region.
	// +kubebuilder:validation:MaxLength:=80
	// +optional
	Name *string `json:"name,omitempty"`

	// Scheme sets the scheme of the load balancer (defaults to internet).
	// +kubebuilder:default=internet
	// +kubebuilder:validation:Enum=internet;intranet
	// +optional
	Scheme *SLBScheme `json:"scheme,omitempty"`

	// VSwitchIDs sets the VSwitches that should be applied to the control plane load balancer.
	// +optional
	VSwitchIDs []string `json:"vswitchIds,omitempty"`

	// HealthCheckProtocol sets the protocol type for SLB health check target.
	// +kubebuilder:validation:Enum=tcp;http
	// +optional
	HealthCheckProtocol *string `json:"healthCheckProtocol,omitempty"`

	// HealthCheck sets custom health check configuration.
	// +optional
	HealthCheck *SLBHealthCheck `json:"healthCheck,omitempty"`

	// AdditionalListeners sets additional listeners for the SLB.
	// +listType=map
	// +listMapKey=port
	// +optional
	AdditionalListeners []SLBListenerSpec `json:"additionalListeners,omitempty"`

	// IngressRules sets the ingress rules for the control plane load balancer.
	// +optional
	IngressRules []IngressRule `json:"ingressRules,omitempty"`

	// CrossZoneLoadBalancing enables cross-zone load balancing for the SLB.
	// Defaults to false.
	// +optional
	CrossZoneLoadBalancing bool `json:"crossZoneLoadBalancing,omitempty"`

	// TODO: NLB/ALB support (Phase 2)
}

// SLBHealthCheck defines health check settings for the SLB.
type SLBHealthCheck struct {
	// IntervalSeconds is the time between health checks.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=50
	// +optional
	IntervalSeconds *int64 `json:"intervalSeconds,omitempty"`

	// TimeoutSeconds is the health check timeout.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=300
	// +optional
	TimeoutSeconds *int64 `json:"timeoutSeconds,omitempty"`

	// HealthyThreshold is the number of successes before marking healthy.
	// +kubebuilder:validation:Minimum=2
	// +kubebuilder:validation:Maximum=10
	// +optional
	HealthyThreshold *int64 `json:"healthyThreshold,omitempty"`

	// UnhealthyThreshold is the number of failures before marking unhealthy.
	// +kubebuilder:validation:Minimum=2
	// +kubebuilder:validation:Maximum=10
	// +optional
	UnhealthyThreshold *int64 `json:"unhealthyThreshold,omitempty"`
}

// SLBListenerSpec defines a listener on the SLB.
type SLBListenerSpec struct {
	// Port is the listener port.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	Port int64 `json:"port"`

	// BackendServerPort is the backend server port.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	BackendServerPort int64 `json:"backendServerPort"`

	// Protocol is the listener protocol (tcp, udp, http, https).
	// +kubebuilder:validation:Enum=tcp;udp;http;https
	// +kubebuilder:default=tcp
	Protocol string `json:"protocol,omitempty"`

	// HealthCheck sets optional custom health check configuration for this listener.
	// +optional
	HealthCheck *SLBHealthCheck `json:"healthCheck,omitempty"`
}

// SLBStatus describes the status of an SLB.
type SLBStatus struct {
	// ID is the SLB ID.
	ID string `json:"id,omitempty"`

	// Name is the SLB name.
	Name string `json:"name,omitempty"`

	// DNSName is the DNS name of the SLB.
	DNSName string `json:"dnsName,omitempty"`

	// Scheme is the SLB scheme.
	Scheme SLBScheme `json:"scheme,omitempty"`

	// AvailabilityZones is the list of availability zones for the SLB.
	AvailabilityZones []string `json:"availabilityZones,omitempty"`

	// VSwitchIDs is the list of VSwitches attached to the SLB.
	VSwitchIDs []string `json:"vswitchIds,omitempty"`

	// SecurityGroupIDs is the list of security groups assigned to the SLB.
	SecurityGroupIDs []string `json:"securityGroupIds,omitempty"`

	// Tags is a map of tags associated with the SLB.
	Tags map[string]string `json:"tags,omitempty"`
}

// IsUnmanaged returns true if the SLB is unmanaged (pre-existing).
func (b *SLBStatus) IsUnmanaged(clusterName string) bool {
	return b.Name != "" && !Tags(b.Tags).HasOwned(clusterName)
}

// IsManaged returns true if SLB is managed by the provider.
func (b *SLBStatus) IsManaged(clusterName string) bool {
	return !b.IsUnmanaged(clusterName)
}

// RouteTable defines an AliCloud routing table.
type RouteTable struct {
	// ID is the route table ID.
	ID string `json:"id"`

	// VPCID is the VPC this route table belongs to.
	// +optional
	VPCID string `json:"vpcId,omitempty"`

	// Type is the route table type (System or Custom).
	// System route tables are auto-created, custom ones are user-defined.
	// +kubebuilder:validation:Enum=System;Custom
	// +optional
	Type string `json:"type,omitempty"`

	// Entries are the route entries in this table.
	// +optional
	Entries []RouteEntry `json:"entries,omitempty"`
}

// NATGateway defines an AliCloud NAT gateway configuration.
type NATGateway struct {
	// ID is the NAT gateway ID.
	// +optional
	ID string `json:"id,omitempty"`

	// VSwitchID is the VSwitch ID that the NAT gateway is associated with.
	// +optional
	VSwitchID string `json:"vswitchId,omitempty"`

	// ZoneID is the availability zone of the NAT gateway.
	// +optional
	ZoneID string `json:"zoneId,omitempty"`

	// EIPAllocationID is the EIP allocation ID bound to the NAT gateway.
	// +optional
	EIPAllocationID string `json:"eipAllocationId,omitempty"`

	// NATType is the type of NAT gateway (Enhanced is the current standard).
	// +kubebuilder:validation:Enum=Enhanced
	// +kubebuilder:default=Enhanced
	// +optional
	NATType string `json:"natType,omitempty"`

	// InternetChargeType is the billing method for the NAT gateway.
	// +kubebuilder:validation:Enum=PayByLcu;PayBySpec
	// +optional
	InternetChargeType string `json:"internetChargeType,omitempty"`

	// Tags is a map of tags associated with the NAT gateway.
	// +optional
	Tags Tags `json:"tags,omitempty"`
}

// EIPAssociation defines an AliCloud Elastic IP address association.
type EIPAssociation struct {
	// AllocationID is the EIP allocation ID.
	// +optional
	AllocationID string `json:"allocationId,omitempty"`

	// PublicIP is the actual public IP address.
	// +optional
	PublicIP string `json:"publicIp,omitempty"`

	// InstanceID is the ID of the instance bound to the EIP.
	// +optional
	InstanceID string `json:"instanceId,omitempty"`

	// InstanceType is the type of instance (Nat, SlbInstance, EcsInstance, NetworkInterface, HaVip).
	// +kubebuilder:validation:Enum=Nat;SlbInstance;EcsInstance;NetworkInterface;HaVip
	// +optional
	InstanceType string `json:"instanceType,omitempty"`

	// InternetChargeType is the billing method for the EIP.
	// +kubebuilder:validation:Enum=PayByTraffic;PayByBandwidth
	// +optional
	InternetChargeType string `json:"internetChargeType,omitempty"`

	// Bandwidth is the maximum bandwidth in Mbps.
	// +optional
	Bandwidth *int64 `json:"bandwidth,omitempty"`

	// Tags is a map of tags associated with the EIP.
	// +optional
	Tags Tags `json:"tags,omitempty"`
}

// SecurityGroupRole defines the role of a security group.
// +kubebuilder:validation:Enum=bastion;node;controlplane;apiserver-lb;lb
type SecurityGroupRole string

var (
	// SecurityGroupBastion is the security group for the bastion host.
	SecurityGroupBastion = SecurityGroupRole("bastion")
	// SecurityGroupNode is the security group for worker nodes.
	SecurityGroupNode = SecurityGroupRole("node")
	// SecurityGroupControlPlane is the security group for control plane nodes.
	SecurityGroupControlPlane = SecurityGroupRole("controlplane")
	// SecurityGroupAPIServerLB is the security group for the API server LB.
	SecurityGroupAPIServerLB = SecurityGroupRole("apiserver-lb")
	// SecurityGroupLB is the security group for the LB.
	SecurityGroupLB = SecurityGroupRole("lb")
)

// SecurityGroup defines an AliCloud security group.
type SecurityGroup struct {
	// ID is the security group ID.
	ID string `json:"id"`

	// Name is the security group name.
	Name string `json:"name"`

	// IngressRules is the inbound rules associated with the security group.
	// +optional
	IngressRules IngressRules `json:"ingressRule,omitempty"`

	// Tags is a map of tags associated with the security group.
	// +optional
	Tags Tags `json:"tags,omitempty"`
}

// String returns a string representation of the security group.
func (s *SecurityGroup) String() string {
	return fmt.Sprintf("id=%s/name=%s", s.ID, s.Name)
}

// SecurityGroupProtocol defines security group protocol types.
type SecurityGroupProtocol string

var (
	// SecurityGroupProtocolAll is for all protocols.
	SecurityGroupProtocolAll = SecurityGroupProtocol("all")
	// SecurityGroupProtocolTCP is for TCP.
	SecurityGroupProtocolTCP = SecurityGroupProtocol("tcp")
	// SecurityGroupProtocolUDP is for UDP.
	SecurityGroupProtocolUDP = SecurityGroupProtocol("udp")
	// SecurityGroupProtocolICMP is for ICMP.
	SecurityGroupProtocolICMP = SecurityGroupProtocol("icmp")
	// SecurityGroupProtocolGRE is for GRE.
	SecurityGroupProtocolGRE = SecurityGroupProtocol("gre")
)

// IngressRule defines a single inbound rule for a security group.
type IngressRule struct {
	// Description provides a description for the ingress rule.
	Description string `json:"description"`

	// Protocol is the protocol for the rule (tcp, udp, icmp, gre, all).
	// +kubebuilder:validation:Enum=tcp;udp;icmp;gre;all
	Protocol SecurityGroupProtocol `json:"protocol"`

	// FromPort is the start of port range.
	FromPort int64 `json:"fromPort"`

	// ToPort is the end of port range.
	ToPort int64 `json:"toPort"`

	// CidrBlocks is the list of CIDR blocks to allow.
	// +optional
	CidrBlocks []string `json:"cidrBlocks,omitempty"`

	// SourceSecurityGroupIDs is a list of source security group IDs.
	// +optional
	SourceSecurityGroupIDs []string `json:"sourceSecurityGroupIDs,omitempty"`

	// SourceSecurityGroupRoles allows referencing security groups by role.
	// The field will be combined with SourceSecurityGroupIDs if specified.
	// +optional
	SourceSecurityGroupRoles []SecurityGroupRole `json:"sourceSecurityGroupRoles,omitempty"`

	// NATGatewayIPsSource indicates use of NAT gateway IPs as the source for the ingress rule.
	// +optional
	NATGatewayIPsSource bool `json:"natGatewayIPsSource,omitempty"`
}

// String returns a string representation of the ingress rule.
func (i IngressRule) String() string {
	return fmt.Sprintf("protocol=%s/range=[%d-%d]/description=%s", i.Protocol, i.FromPort, i.ToPort, i.Description)
}

// Equals returns true if two IngressRule are equal.
func (i *IngressRule) Equals(o *IngressRule) bool {
	if len(i.CidrBlocks) != len(o.CidrBlocks) {
		return false
	}

	sort.Strings(i.CidrBlocks)
	sort.Strings(o.CidrBlocks)
	for idx, v := range i.CidrBlocks {
		if v != o.CidrBlocks[idx] {
			return false
		}
	}

	if len(i.SourceSecurityGroupIDs) != len(o.SourceSecurityGroupIDs) {
		return false
	}

	sort.Strings(i.SourceSecurityGroupIDs)
	sort.Strings(o.SourceSecurityGroupIDs)
	for idx, v := range i.SourceSecurityGroupIDs {
		if v != o.SourceSecurityGroupIDs[idx] {
			return false
		}
	}

	if i.Description != o.Description || i.Protocol != o.Protocol {
		return false
	}

	switch i.Protocol {
	case SecurityGroupProtocolTCP, SecurityGroupProtocolUDP, SecurityGroupProtocolICMP:
		return i.FromPort == o.FromPort && i.ToPort == o.ToPort
	case SecurityGroupProtocolAll, SecurityGroupProtocolGRE:
		// FromPort/ToPort are not applicable
	}

	return true
}

// IngressRules is a slice of IngressRule.
type IngressRules []IngressRule

// Difference returns the difference between this slice and the other slice.
func (i IngressRules) Difference(o IngressRules) IngressRules {
	var out IngressRules
	for index := range i {
		x := i[index]
		found := false
		for oIndex := range o {
			y := o[oIndex]
			if x.Equals(&y) {
				found = true
				break
			}
		}
		if !found {
			out = append(out, x)
		}
	}
	return out
}

// CNISpec defines configuration for CNI.
type CNISpec struct {
	// CNIIngressRules specify rules to apply to control plane and worker node security groups.
	// The source for the rule will be set to control plane and worker security group IDs.
	CNIIngressRules CNIIngressRules `json:"cniIngressRules,omitempty"`
}

// CNIIngressRules is a slice of CNIIngressRule.
type CNIIngressRules []CNIIngressRule

// CNIIngressRule defines an ingress rule for CNI requirements.
type CNIIngressRule struct {
	Description string                `json:"description"`
	Protocol    SecurityGroupProtocol `json:"protocol"`
	FromPort    int64                 `json:"fromPort"`
	ToPort      int64                 `json:"toPort"`
}

// CidrBlocks is a type alias for a slice of CIDR strings.
type CidrBlocks []string

// IPv4CidrBlocks returns only IPv4 CIDR blocks.
func (c CidrBlocks) IPv4CidrBlocks() CidrBlocks {
	var cidrs CidrBlocks
	for _, cidr := range c {
		if !strings.Contains(cidr, ":") {
			cidrs = append(cidrs, cidr)
		}
	}
	return cidrs
}

// IPv6CidrBlocks returns only IPv6 CIDR blocks.
func (c CidrBlocks) IPv6CidrBlocks() CidrBlocks {
	var cidrs CidrBlocks
	for _, cidr := range c {
		if strings.Contains(cidr, ":") {
			cidrs = append(cidrs, cidr)
		}
	}
	return cidrs
}

// SNATEntry defines a Source NAT entry on an AliCloud NAT Gateway.
// SNAT entries allow instances in a VSwitch to access the internet through
// the NAT gateway's EIP.
type SNATEntry struct {
	// ID is the SNAT entry ID.
	// +optional
	ID string `json:"id,omitempty"`

	// VSwitchID is the VSwitch that this SNAT entry applies to.
	// +optional
	VSwitchID string `json:"vswitchId,omitempty"`

	// SNATIPAddress is the public IP address used for SNAT (the EIP).
	// +optional
	SNATIPAddress string `json:"snatIpAddress,omitempty"`

	// Status is the SNAT entry status (Available, Pending, Deleting).
	// +optional
	Status string `json:"status,omitempty"`
}

// DNATEntry defines a Destination NAT entry on an AliCloud NAT Gateway.
// DNAT entries map an external IP/port to an internal IP/port.
type DNATEntry struct {
	// ID is the DNAT entry ID.
	// +optional
	ID string `json:"id,omitempty"`

	// ExternalIP is the public IP address (EIP) for DNAT.
	// +optional
	ExternalIP string `json:"externalIp,omitempty"`

	// ExternalPort is the public port for DNAT.
	// +optional
	ExternalPort string `json:"externalPort,omitempty"`

	// InternalIP is the private IP address for DNAT.
	// +optional
	InternalIP string `json:"internalIp,omitempty"`

	// InternalPort is the private port for DNAT.
	// +optional
	InternalPort string `json:"internalPort,omitempty"`

	// IPProtocol is the protocol (TCP, UDP, Any).
	// +kubebuilder:validation:Enum=TCP;UDP;Any
	// +optional
	IPProtocol string `json:"ipProtocol,omitempty"`

	// Status is the DNAT entry status.
	// +optional
	Status string `json:"status,omitempty"`
}

// RouteEntryType defines the type of a route entry.
type RouteEntryType string

var (
	// RouteEntryTypeSystem indicates a system route entry auto-created by AliCloud.
	RouteEntryTypeSystem = RouteEntryType("System")
	// RouteEntryTypeCustom indicates a custom route entry created by the user.
	RouteEntryTypeCustom = RouteEntryType("Custom")
)

// RouteEntry defines a route entry in an AliCloud route table.
type RouteEntry struct {
	// DestinationCIDRBlock is the destination CIDR for this route entry.
	DestinationCIDRBlock string `json:"destinationCidrBlock"`

	// NextHopID is the ID of the next hop (e.g., NAT Gateway ID, ECS instance ID).
	// +optional
	NextHopID string `json:"nextHopId,omitempty"`

	// NextHopType is the type of next hop (Instance, NatGateway, VpnGateway, RouterInterface).
	// +kubebuilder:validation:Enum=Instance;NatGateway;VpnGateway;RouterInterface;HaVip;NetworkInterface
	// +optional
	NextHopType string `json:"nextHopType,omitempty"`

	// Type is the route entry type (System or Custom).
	// +optional
	Type RouteEntryType `json:"type,omitempty"`

	// Status is the route entry status.
	// +optional
	Status string `json:"status,omitempty"`
}

// NATGatewaySpec defines the desired configuration for an AliCloud NAT Gateway.
// This is used in the cluster spec to define how NAT gateways should be created.
type NATGatewaySpec struct {
	// NATType is the type of NAT gateway (Enhanced is the current standard).
	// +kubebuilder:validation:Enum=Enhanced
	// +kubebuilder:default=Enhanced
	// +optional
	NATType string `json:"natType,omitempty"`

	// InternetChargeType is the billing method for the NAT gateway.
	// +kubebuilder:validation:Enum=PayByLcu;PayBySpec
	// +kubebuilder:default=PayByLcu
	// +optional
	InternetChargeType string `json:"internetChargeType,omitempty"`

	// VSwitchID is the VSwitch where the NAT gateway is placed.
	// If unset, one will be selected from the public VSwitches.
	// +optional
	VSwitchID string `json:"vswitchId,omitempty"`
}

// EIPSpec defines the desired configuration for an Elastic IP address.
type EIPSpec struct {
	// Bandwidth is the maximum bandwidth in Mbps.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default=5
	// +optional
	Bandwidth *int64 `json:"bandwidth,omitempty"`

	// InternetChargeType is the billing method for the EIP (PayByTraffic, PayByBandwidth).
	// +kubebuilder:validation:Enum=PayByTraffic;PayByBandwidth
	// +kubebuilder:default=PayByTraffic
	// +optional
	InternetChargeType string `json:"internetChargeType,omitempty"`

	// ISP is the Internet Service Provider. Valid values: BGP (multi-line) and BGP_PRO (premium multi-line).
	// +kubebuilder:validation:Enum=BGP;BGP_PRO
	// +optional
	ISP string `json:"isp,omitempty"`
}

// NATGatewayStatus describes the observed state of a NAT Gateway.
type NATGatewayStatus struct {
	// ID is the NAT gateway ID.
	// +optional
	ID string `json:"id,omitempty"`

	// VSwitchID is the VSwitch where the NAT gateway resides.
	// +optional
	VSwitchID string `json:"vswitchId,omitempty"`

	// ZoneID is the availability zone of the NAT gateway.
	// +optional
	ZoneID string `json:"zoneId,omitempty"`

	// EIPID is the EIP allocation ID bound to the NAT gateway.
	// +optional
	EIPID string `json:"eipId,omitempty"`

	// PublicIP is the public IP address of the NAT gateway (the EIP).
	// +optional
	PublicIP string `json:"publicIp,omitempty"`

	// SNATTableID is the ID of the SNAT table associated with this NAT gateway.
	// +optional
	SNATTableID string `json:"snatTableId,omitempty"`

	// Status is the NAT gateway status (Available, Creating, Deleting, etc.).
	// +optional
	Status string `json:"status,omitempty"`

	// Tags is a map of tags associated with the NAT gateway.
	// +optional
	Tags Tags `json:"tags,omitempty"`
}

// SLBType defines the type of server load balancer.
type SLBType string

var (
	// SLBTypeCLB is the Classic Load Balancer type (current default).
	SLBTypeCLB = SLBType("CLB")
	// SLBTypeNLB is the Network Load Balancer type (TODO: future support).
	SLBTypeNLB = SLBType("NLB")
	// SLBTypeALB is the Application Load Balancer type (TODO: future support).
	SLBTypeALB = SLBType("ALB")
)
