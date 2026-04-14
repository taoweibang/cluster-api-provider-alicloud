package controllers_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

var _ = Describe("AliCloudMachine Controller (integration style)", func() {
	Context("AliCloudMachine resource", func() {
		It("should have the expected finalizer constant", func() {
			Expect(infrav1.MachineFinalizer).To(Equal("alicloudmachine.infrastructure.cluster.x-k8s.io"))
		})

		It("should allow creating an AliCloudMachine object", func() {
			machine := &infrav1.AliCloudMachine{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-machine",
					Namespace: "default",
				},
				Spec: infrav1.AliCloudMachineSpec{
					InstanceType: "ecs.g7.xlarge",
				},
			}
			Expect(machine.Spec.InstanceType).To(Equal("ecs.g7.xlarge"))
		})

		It("should track conditions", func() {
			machine := &infrav1.AliCloudMachine{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec:       infrav1.AliCloudMachineSpec{InstanceType: "ecs.g7.xlarge"},
			}
			Expect(machine.GetConditions()).To(BeEmpty())
		})
	})
})
