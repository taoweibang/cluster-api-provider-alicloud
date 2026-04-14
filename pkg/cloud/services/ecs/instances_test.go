package ecs

import (
	"testing"

	"github.com/alibabacloud-go/ecs-20140526/v4/client"
	"github.com/alibabacloud-go/tea/tea"
	. "github.com/onsi/gomega"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

func TestSdkInstanceToInfra(t *testing.T) {
	g := NewWithT(t)

	sdkInstance := &client.DescribeInstancesResponseBodyInstancesInstance{
		InstanceId:   tea.String("i-test-123"),
		Status:       tea.String("Running"),
		InstanceType: tea.String("ecs.g7.xlarge"),
		ImageId:      tea.String("aliyun_3_x64_20G_alibase_20230727.vhd"),
		ZoneId:       tea.String("cn-hangzhou-a"),
		HostName:     tea.String("test-node"),
		KeyPairName:  tea.String("my-keypair"),
		VpcAttributes: &client.DescribeInstancesResponseBodyInstancesInstanceVpcAttributes{
			VSwitchId: tea.String("vsw-abc"),
			PrivateIpAddress: &client.DescribeInstancesResponseBodyInstancesInstanceVpcAttributesPrivateIpAddress{
				IpAddress: []*string{tea.String("10.0.1.5")},
			},
		},
		SecurityGroupIds: &client.DescribeInstancesResponseBodyInstancesInstanceSecurityGroupIds{
			SecurityGroupId: []*string{tea.String("sg-111"), tea.String("sg-222")},
		},
		Tags: &client.DescribeInstancesResponseBodyInstancesInstanceTags{
			Tag: []*client.DescribeInstancesResponseBodyInstancesInstanceTagsTag{
				{TagKey: tea.String("Name"), TagValue: tea.String("test-node")},
				{TagKey: tea.String("env"), TagValue: tea.String("prod")},
			},
		},
	}

	instance := sdkInstanceToInfra(sdkInstance)

	g.Expect(instance.ID).To(Equal("i-test-123"))
	g.Expect(instance.State).To(Equal(infrav1.InstanceStateRunning))
	g.Expect(instance.Type).To(Equal("ecs.g7.xlarge"))
	g.Expect(instance.ImageID).To(Equal("aliyun_3_x64_20G_alibase_20230727.vhd"))
	g.Expect(instance.AvailabilityZone).To(Equal("cn-hangzhou-a"))
	g.Expect(instance.HostName).To(Equal("test-node"))
	g.Expect(instance.KeyPairName).NotTo(BeNil())
	g.Expect(*instance.KeyPairName).To(Equal("my-keypair"))
	g.Expect(instance.VSwitchID).To(Equal("vsw-abc"))
	g.Expect(instance.PrivateIP).To(HaveValue(Equal("10.0.1.5")))
	g.Expect(instance.SecurityGroupIDs).To(HaveLen(2))
	g.Expect(instance.SecurityGroupIDs).To(ContainElement("sg-111"))
	g.Expect(instance.Tags).To(HaveLen(2))
	g.Expect(instance.Tags["Name"]).To(Equal("test-node"))
}

func TestSdkInstanceToInfraMinimal(t *testing.T) {
	g := NewWithT(t)

	sdkInstance := &client.DescribeInstancesResponseBodyInstancesInstance{
		InstanceId:   tea.String("i-min-456"),
		Status:       tea.String("Pending"),
		InstanceType: tea.String("ecs.t6-c1m1.large"),
	}

	instance := sdkInstanceToInfra(sdkInstance)

	g.Expect(instance.ID).To(Equal("i-min-456"))
	g.Expect(instance.State).To(Equal(infrav1.InstanceStatePending))
	g.Expect(instance.Type).To(Equal("ecs.t6-c1m1.large"))
	g.Expect(instance.VSwitchID).To(BeEmpty())
	g.Expect(instance.SecurityGroupIDs).To(BeNil())
	g.Expect(instance.Tags).To(BeNil())
}
