package webhooks_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/webhooks"
)

var _ = Describe("AliCloudMachine Webhook", func() {
	var w *webhooks.AliCloudMachineWebhook

	BeforeEach(func() {
		w = &webhooks.AliCloudMachineWebhook{}
	})

	Context("ValidateCreate", func() {
		It("should reject machine with empty instance type", func() {
			machine := &infrav1.AliCloudMachine{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec:       infrav1.AliCloudMachineSpec{},
			}
			_, err := w.ValidateCreate(context.TODO(), machine)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("instanceType"))
		})

		It("should accept machine with valid instance type", func() {
			machine := &infrav1.AliCloudMachine{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec:       infrav1.AliCloudMachineSpec{InstanceType: "ecs.g7.xlarge"},
			}
			_, err := w.ValidateCreate(context.TODO(), machine)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Context("ValidateUpdate", func() {
		It("should reject instance type change", func() {
			oldMachine := &infrav1.AliCloudMachine{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec:       infrav1.AliCloudMachineSpec{InstanceType: "ecs.g7.xlarge"},
			}
			newMachine := oldMachine.DeepCopy()
			newMachine.Spec.InstanceType = "ecs.g7.2xlarge"

			_, err := w.ValidateUpdate(context.TODO(), oldMachine, newMachine)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("immutable"))
		})

		It("should accept update without instance type change", func() {
			oldMachine := &infrav1.AliCloudMachine{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec:       infrav1.AliCloudMachineSpec{InstanceType: "ecs.g7.xlarge"},
			}
			newMachine := oldMachine.DeepCopy()
			newMachine.Spec.AdditionalTags = infrav1.Tags{"env": "test"}

			_, err := w.ValidateUpdate(context.TODO(), oldMachine, newMachine)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Context("ValidateDelete", func() {
		It("should always succeed", func() {
			_, err := w.ValidateDelete(context.TODO(), &infrav1.AliCloudMachine{})
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Context("Default", func() {
		It("should succeed", func() {
			Expect(w.Default(context.TODO(), &infrav1.AliCloudMachine{})).To(Succeed())
		})
	})
})
