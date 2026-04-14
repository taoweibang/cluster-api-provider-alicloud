package controllers_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

var _ = Describe("AliCloudCluster Controller (integration style)", func() {
	Context("AliCloudCluster resource defaults", func() {
		It("should set default control plane load balancer scheme", func() {
			cluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-cluster",
					Namespace: "default",
				},
				Spec: infrav1.AliCloudClusterSpec{
					Region: "cn-hangzhou",
				},
			}
			cluster.Default()
			Expect(cluster.Spec.ControlPlaneLoadBalancer).NotTo(BeNil())
			Expect(cluster.Spec.ControlPlaneLoadBalancer.Scheme).NotTo(BeNil())
			Expect(*cluster.Spec.ControlPlaneLoadBalancer.Scheme).To(Equal(infrav1.SLBSchemeInternet))
		})

		It("should set default bastion instance type", func() {
			cluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec:       infrav1.AliCloudClusterSpec{Region: "cn-hangzhou"},
			}
			cluster.Default()
			Expect(cluster.Spec.Bastion.InstanceType).To(Equal(infrav1.DefaultBastionInstanceType))
		})

		It("should set default bastion allowed CIDR blocks", func() {
			cluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec:       infrav1.AliCloudClusterSpec{Region: "cn-hangzhou"},
			}
			cluster.Default()
			Expect(cluster.Spec.Bastion.AllowedCIDRBlocks).To(HaveLen(1))
			Expect(cluster.Spec.Bastion.AllowedCIDRBlocks[0]).To(Equal("0.0.0.0/0"))
		})

		It("should default identityRef to controller identity default", func() {
			cluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec:       infrav1.AliCloudClusterSpec{Region: "cn-hangzhou"},
			}
			cluster.Default()
			Expect(cluster.Spec.IdentityRef).NotTo(BeNil())
			Expect(cluster.Spec.IdentityRef.Kind).To(Equal(infrav1.ControllerIdentityKind))
			Expect(cluster.Spec.IdentityRef.Name).To(Equal(infrav1.AliCloudClusterControllerIdentityName))
		})
	})
})
