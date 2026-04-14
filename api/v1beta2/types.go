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
	"strings"

	"k8s.io/apimachinery/pkg/util/sets"

	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
)

const (
	// ExternalResourceGCAnnotation indicates if external resources should be garbage collected.
	ExternalResourceGCAnnotation = "alicloud.cluster.x-k8s.io/external-resource-gc"

	// ExternalResourceGCTasksAnnotation indicates which external resource GC tasks to execute.
	ExternalResourceGCTasksAnnotation = "alicloud.cluster.x-k8s.io/external-resource-tasks-gc"
)

// GCTask defines a task to be executed by the garbage collector.
type GCTask string

var (
	// GCTaskLoadBalancer defines a task to clean up resources for load balancers.
	GCTaskLoadBalancer = GCTask("load-balancer")

	// GCTaskSecurityGroup defines a task to clean up resources for security groups.
	GCTaskSecurityGroup = GCTask("security-group")

	// GCTaskBackendServerGroup defines a task to clean up SLB backend server groups.
	GCTaskBackendServerGroup = GCTask("backend-server-group")

	// GCTaskNATGateway defines a task to clean up NAT gateways and associated resources.
	GCTaskNATGateway = GCTask("nat-gateway")
)

// AliCloudResourceReference is a reference to a specific AliCloud resource by ID.
type AliCloudResourceReference struct {
	// ID of resource.
	// +optional
	ID *string `json:"id,omitempty"`
}

// Filter is a filter used to identify an AliCloud resource.
type Filter struct {
	// Name of the filter. Filter names are case-sensitive.
	Name string `json:"name"`

	// Values includes one or more filter values. Filter values are case-sensitive.
	Values []string `json:"values"`
}

// AliCloudMachineProviderConditionType is a valid value for machine provider conditions.
type AliCloudMachineProviderConditionType string

const (
	// MachineCreated indicates whether the machine has been created or not.
	MachineCreated AliCloudMachineProviderConditionType = "MachineCreated"
)

// AZSelectionScheme defines the scheme of selecting AZs.
type AZSelectionScheme string

var (
	// AZSelectionSchemeOrdered will select AZs based on alphabetical order.
	AZSelectionSchemeOrdered = AZSelectionScheme("Ordered")

	// AZSelectionSchemeRandom will select AZs randomly.
	AZSelectionSchemeRandom = AZSelectionScheme("Random")
)

// InstanceState describes the state of an ECS instance.
type InstanceState string

var (
	// InstanceStatePending is the string representing an instance in a pending state.
	InstanceStatePending = InstanceState("Pending")

	// InstanceStateStarting is reported by ECS while the instance is booting (between Stopped and Running).
	InstanceStateStarting = InstanceState("Starting")

	// InstanceStateRunning is the string representing an instance in a running state.
	InstanceStateRunning = InstanceState("Running")

	// InstanceStateStopping is the string representing an instance being stopped.
	InstanceStateStopping = InstanceState("Stopping")

	// InstanceStateStopped is the string representing an instance that has been stopped.
	InstanceStateStopped = InstanceState("Stopped")

	// InstanceStateDeleted is the string representing an instance that has been deleted.
	InstanceStateDeleted = InstanceState("Deleted")

	// InstanceRunningStates defines the set of states in which an ECS instance is
	// running or going to be running soon.
	InstanceRunningStates = sets.NewString(
		string(InstanceStatePending),
		string(InstanceStateStarting),
		string(InstanceStateRunning),
	)

	// InstanceOperationalStates defines the set of states in which an ECS instance is
	// or can return to running.
	InstanceOperationalStates = InstanceRunningStates.Union(
		sets.NewString(
			string(InstanceStateStopping),
			string(InstanceStateStopped),
		),
	)

	// InstanceKnownStates represents all known ECS instance states.
	InstanceKnownStates = InstanceOperationalStates.Union(
		sets.NewString(
			string(InstanceStateDeleted),
		),
	)
)

// Instance describes an AliCloud ECS instance.
type Instance struct {
	ID string `json:"id"`

	// The current state of the instance.
	State InstanceState `json:"instanceState,omitempty"`

	// The instance type.
	Type string `json:"type,omitempty"`

	// The ID of the VSwitch of the instance.
	VSwitchID string `json:"vswitchId,omitempty"`

	// The ID of the image used to launch the instance.
	ImageID string `json:"imageId,omitempty"`

	// The name of the SSH key pair.
	KeyPairName *string `json:"keyPairName,omitempty"`

	// SecurityGroupIDs are the security group IDs this instance belongs to.
	SecurityGroupIDs []string `json:"securityGroupIds,omitempty"`

	// UserData is the raw data script passed to the instance.
	UserData *string `json:"userData,omitempty"`

	// RAMRoleName is the RAM role associated with the instance.
	RAMRoleName string `json:"ramRoleName,omitempty"`

	// Addresses contains the instance associated addresses.
	Addresses []clusterv1beta1.MachineAddress `json:"addresses,omitempty"`

	// The private IP address assigned to the instance.
	PrivateIP *string `json:"privateIp,omitempty"`

	// The public IP address assigned to the instance, if applicable.
	PublicIP *string `json:"publicIp,omitempty"`

	// SystemDisk is the configuration for the system disk.
	// +optional
	SystemDisk *Disk `json:"systemDisk,omitempty"`

	// DataDisks is the configuration for data disks.
	// +optional
	DataDisks []Disk `json:"dataDisks,omitempty"`

	// The tags associated with the instance.
	Tags map[string]string `json:"tags,omitempty"`

	// Availability zone of the instance.
	AvailabilityZone string `json:"availabilityZone,omitempty"`

	// SpotStrategy for spot instances (NoSpot, SpotWithPriceLimit, SpotAsPriceGo).
	SpotStrategy *string `json:"spotStrategy,omitempty"`

	// InternetAccessible configuration.
	// +optional
	InternetAccessible *InternetAccessible `json:"internetAccessible,omitempty"`

	// NetworkInterfaces are ENIs attached to the instance.
	// +optional
	NetworkInterfaces []string `json:"networkInterfaces,omitempty"`

	// PublicIPOnLaunch indicates whether to associate a public IP on instance launch.
	// +optional
	PublicIPOnLaunch *bool `json:"publicIPOnLaunch,omitempty"`

	// DiskIDs is the list of disk IDs attached to the instance.
	// +optional
	DiskIDs []string `json:"diskIDs,omitempty"`

	// HostName is the hostname of the instance.
	// +optional
	HostName string `json:"hostName,omitempty"`

	// DeploymentSetID is the deployment set this instance belongs to.
	// +optional
	DeploymentSetID string `json:"deploymentSetId,omitempty"`
}

// DiskCategory describes the ECS disk category.
type DiskCategory string

var (
	// DiskCategoryCloudESSD is an enhanced SSD.
	DiskCategoryCloudESSD = DiskCategory("cloud_essd")
	// DiskCategoryCloudSSD is an SSD disk.
	DiskCategoryCloudSSD = DiskCategory("cloud_ssd")
	// DiskCategoryCloudEfficiency is an ultra disk.
	DiskCategoryCloudEfficiency = DiskCategory("cloud_efficiency")
	// DiskCategoryCloud is a basic disk.
	DiskCategoryCloud = DiskCategory("cloud")
	// DiskCategoryCloudESSDAuto is an AutoPL ESSD.
	DiskCategoryCloudESSDAuto = DiskCategory("cloud_essd_entry")
)

// Disk encapsulates the configuration options for a disk.
type Disk struct {
	// DeviceName is the device name (e.g. /dev/xvda).
	// +optional
	DeviceName string `json:"deviceName,omitempty"`

	// Size specifies disk size in GiB.
	// +kubebuilder:validation:Minimum=20
	Size int64 `json:"size"`

	// Category is the disk category (cloud_essd, cloud_ssd, cloud_efficiency, cloud).
	// +kubebuilder:validation:Enum=cloud_essd;cloud_ssd;cloud_efficiency;cloud;cloud_essd_entry
	// +optional
	Category DiskCategory `json:"category,omitempty"`

	// PerformanceLevel is the performance level for ESSD (PL0, PL1, PL2, PL3).
	// +kubebuilder:validation:Enum=PL0;PL1;PL2;PL3
	// +optional
	PerformanceLevel *string `json:"performanceLevel,omitempty"`

	// IOPS is the number of IOPS requested for the disk. Only applicable to certain categories.
	// +optional
	IOPS *int64 `json:"iops,omitempty"`

	// Encrypted specifies whether the disk is encrypted.
	// +optional
	Encrypted *bool `json:"encrypted,omitempty"`

	// KMSKeyID is the KMS key to use for disk encryption.
	// +optional
	KMSKeyID string `json:"kmsKeyID,omitempty"`

	// SnapshotID is an optional snapshot to create the disk from.
	// +optional
	SnapshotID string `json:"snapshotId,omitempty"`
}

// OSSBucket defines a supporting OSS bucket for the cluster.
type OSSBucket struct {
	// Name defines name of OSS Bucket to be created.
	// +kubebuilder:validation:MinLength:=3
	// +kubebuilder:validation:MaxLength:=63
	Name string `json:"name"`

	// PresignedURLDuration defines the duration for which presigned URLs are valid.
	// +optional
	PresignedURLDuration *int64 `json:"presignedURLDuration,omitempty"`

	// BestEffortDeleteObjects defines whether access/permission errors during
	// object deletion should be ignored.
	// +optional
	BestEffortDeleteObjects *bool `json:"bestEffortDeleteObjects,omitempty"`
}

// SpotMarketOptions defines the options available to a user when configuring
// Machines to run on Spot instances.
type SpotMarketOptions struct {
	// SpotStrategy is the spot instance strategy (NoSpot, SpotWithPriceLimit, SpotAsPriceGo).
	// +kubebuilder:validation:Enum=NoSpot;SpotWithPriceLimit;SpotAsPriceGo
	// +optional
	SpotStrategy *string `json:"spotStrategy,omitempty"`

	// MaxPrice defines the maximum price the user is willing to pay for Spot VM instances.
	// +optional
	MaxPrice *float64 `json:"maxPrice,omitempty"`
}

// VSwitchSchemaType is re-exported here for discoverability.
// See network_types.go for the actual definition.
// Name returns the schema type name without the Prefer prefix.
func (s *VSwitchSchemaType) Name() string {
	return strings.ToLower(strings.TrimPrefix(string(*s), "Prefer"))
}
