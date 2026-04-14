package webhooks_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/webhooks"
)

var _ = Describe("AliCloudClusterControllerIdentity Webhook", func() {
	var w *webhooks.AliCloudClusterControllerIdentityWebhook

	BeforeEach(func() {
		w = &webhooks.AliCloudClusterControllerIdentityWebhook{}
	})

	Context("ValidateCreate", func() {
		It("should reject identity with wrong name", func() {
			identity := &infrav1.AliCloudClusterControllerIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: "wrong-name"},
			}
			_, err := w.ValidateCreate(context.TODO(), identity)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("singleton"))
		})

		It("should accept identity with correct name", func() {
			identity := &infrav1.AliCloudClusterControllerIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: infrav1.AliCloudClusterControllerIdentityName},
			}
			_, err := w.ValidateCreate(context.TODO(), identity)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Context("ValidateUpdate", func() {
		It("should always succeed", func() {
			_, err := w.ValidateUpdate(context.TODO(), &infrav1.AliCloudClusterControllerIdentity{}, &infrav1.AliCloudClusterControllerIdentity{})
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Context("ValidateDelete", func() {
		It("should always succeed", func() {
			_, err := w.ValidateDelete(context.TODO(), &infrav1.AliCloudClusterControllerIdentity{})
			Expect(err).NotTo(HaveOccurred())
		})
	})
})
