package webhooks_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/webhooks"
)

var _ = Describe("AliCloudMachineTemplate Webhook", func() {
	var w *webhooks.AliCloudMachineTemplateWebhook

	BeforeEach(func() {
		w = &webhooks.AliCloudMachineTemplateWebhook{}
	})

	Context("ValidateCreate", func() {
		It("should reject template with empty instance type", func() {
			tmpl := &infrav1.AliCloudMachineTemplate{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec: infrav1.AliCloudMachineTemplateSpec{
					Template: infrav1.AliCloudMachineTemplateResource{
						Spec: infrav1.AliCloudMachineSpec{},
					},
				},
			}
			_, err := w.ValidateCreate(context.TODO(), tmpl)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("instanceType"))
		})

		It("should accept template with valid instance type", func() {
			tmpl := &infrav1.AliCloudMachineTemplate{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec: infrav1.AliCloudMachineTemplateSpec{
					Template: infrav1.AliCloudMachineTemplateResource{
						Spec: infrav1.AliCloudMachineSpec{InstanceType: "ecs.g7.xlarge"},
					},
				},
			}
			_, err := w.ValidateCreate(context.TODO(), tmpl)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Context("ValidateUpdate", func() {
		It("should always succeed", func() {
			_, err := w.ValidateUpdate(context.TODO(), &infrav1.AliCloudMachineTemplate{}, &infrav1.AliCloudMachineTemplate{})
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Context("ValidateDelete", func() {
		It("should always succeed", func() {
			_, err := w.ValidateDelete(context.TODO(), &infrav1.AliCloudMachineTemplate{})
			Expect(err).NotTo(HaveOccurred())
		})
	})
})
