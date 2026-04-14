package webhooks_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/webhooks"
)

var _ = Describe("AliCloudClusterStaticIdentity Webhook", func() {
	var w *webhooks.AliCloudClusterStaticIdentityWebhook

	BeforeEach(func() {
		w = &webhooks.AliCloudClusterStaticIdentityWebhook{}
	})

	Context("ValidateCreate", func() {
		It("should reject identity with empty secretRef", func() {
			identity := &infrav1.AliCloudClusterStaticIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
				Spec:       infrav1.AliCloudClusterStaticIdentitySpec{},
			}
			_, err := w.ValidateCreate(context.TODO(), identity)
			Expect(err).To(HaveOccurred())
		})

		It("should accept identity with valid secretRef", func() {
			identity := &infrav1.AliCloudClusterStaticIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
				Spec: infrav1.AliCloudClusterStaticIdentitySpec{
					SecretRef: "my-secret",
				},
			}
			_, err := w.ValidateCreate(context.TODO(), identity)
			Expect(err).NotTo(HaveOccurred())
		})

		It("should reject identity with invalid namespace selector", func() {
			identity := &infrav1.AliCloudClusterStaticIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
				Spec: infrav1.AliCloudClusterStaticIdentitySpec{
					SecretRef: "my-secret",
					AliCloudClusterIdentitySpec: infrav1.AliCloudClusterIdentitySpec{
						AllowedNamespaces: &infrav1.AllowedNamespaces{
							Selector: metav1.LabelSelector{
								MatchExpressions: []metav1.LabelSelectorRequirement{
									{Key: "key", Operator: "InvalidOp", Values: []string{"val"}},
								},
							},
						},
					},
				},
			}
			_, err := w.ValidateCreate(context.TODO(), identity)
			Expect(err).To(HaveOccurred())
		})
	})

	Context("ValidateUpdate", func() {
		It("should reject secretRef change", func() {
			oldIdentity := &infrav1.AliCloudClusterStaticIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
				Spec:       infrav1.AliCloudClusterStaticIdentitySpec{SecretRef: "secret-1"},
			}
			newIdentity := oldIdentity.DeepCopy()
			newIdentity.Spec.SecretRef = "secret-2"

			_, err := w.ValidateUpdate(context.TODO(), oldIdentity, newIdentity)
			Expect(err).To(HaveOccurred())
		})

		It("should accept update without secretRef change", func() {
			oldIdentity := &infrav1.AliCloudClusterStaticIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
				Spec:       infrav1.AliCloudClusterStaticIdentitySpec{SecretRef: "secret-1"},
			}
			newIdentity := oldIdentity.DeepCopy()

			_, err := w.ValidateUpdate(context.TODO(), oldIdentity, newIdentity)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Context("ValidateDelete", func() {
		It("should always succeed", func() {
			_, err := w.ValidateDelete(context.TODO(), &infrav1.AliCloudClusterStaticIdentity{})
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Context("Default", func() {
		It("should succeed", func() {
			Expect(w.Default(context.TODO(), &infrav1.AliCloudClusterStaticIdentity{})).To(Succeed())
		})
	})
})
