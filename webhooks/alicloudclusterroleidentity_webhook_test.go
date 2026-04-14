package webhooks_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/webhooks"
)

var _ = Describe("AliCloudClusterRoleIdentity Webhook", func() {
	var w *webhooks.AliCloudClusterRoleIdentityWebhook

	BeforeEach(func() {
		w = &webhooks.AliCloudClusterRoleIdentityWebhook{}
	})

	Context("ValidateCreate", func() {
		It("should reject identity with nil sourceIdentityRef", func() {
			identity := &infrav1.AliCloudClusterRoleIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
				Spec: infrav1.AliCloudClusterRoleIdentitySpec{
					RoleARN: "acs:ram::1234567890:role/test-role",
				},
			}
			_, err := w.ValidateCreate(context.TODO(), identity)
			Expect(err).To(HaveOccurred())
		})

		It("should reject identity with empty roleARN", func() {
			identity := &infrav1.AliCloudClusterRoleIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
				Spec: infrav1.AliCloudClusterRoleIdentitySpec{
					SourceIdentityRef: &infrav1.AliCloudIdentityReference{
						Name: "controller",
						Kind: infrav1.ControllerIdentityKind,
					},
				},
			}
			_, err := w.ValidateCreate(context.TODO(), identity)
			Expect(err).To(HaveOccurred())
		})

		It("should accept valid identity", func() {
			identity := &infrav1.AliCloudClusterRoleIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
				Spec: infrav1.AliCloudClusterRoleIdentitySpec{
					RoleARN: "acs:ram::1234567890:role/test-role",
					SourceIdentityRef: &infrav1.AliCloudIdentityReference{
						Name: "controller",
						Kind: infrav1.ControllerIdentityKind,
					},
				},
			}
			_, err := w.ValidateCreate(context.TODO(), identity)
			Expect(err).NotTo(HaveOccurred())
		})

		It("should reject identity with invalid namespace selector", func() {
			identity := &infrav1.AliCloudClusterRoleIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
				Spec: infrav1.AliCloudClusterRoleIdentitySpec{
					RoleARN: "acs:ram::1234567890:role/test-role",
					SourceIdentityRef: &infrav1.AliCloudIdentityReference{
						Name: "controller",
						Kind: infrav1.ControllerIdentityKind,
					},
					AliCloudClusterIdentitySpec: infrav1.AliCloudClusterIdentitySpec{
						AllowedNamespaces: &infrav1.AllowedNamespaces{
							Selector: metav1.LabelSelector{
								MatchExpressions: []metav1.LabelSelectorRequirement{
									{Key: "key", Operator: "BadOp", Values: []string{"val"}},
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
		It("should reject setting sourceIdentityRef to nil when it was set", func() {
			oldIdentity := &infrav1.AliCloudClusterRoleIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
				Spec: infrav1.AliCloudClusterRoleIdentitySpec{
					RoleARN: "acs:ram::1234567890:role/test-role",
					SourceIdentityRef: &infrav1.AliCloudIdentityReference{
						Name: "controller",
						Kind: infrav1.ControllerIdentityKind,
					},
				},
			}
			newIdentity := oldIdentity.DeepCopy()
			newIdentity.Spec.SourceIdentityRef = nil

			_, err := w.ValidateUpdate(context.TODO(), oldIdentity, newIdentity)
			Expect(err).To(HaveOccurred())
		})

		It("should accept valid update", func() {
			oldIdentity := &infrav1.AliCloudClusterRoleIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: "test"},
				Spec: infrav1.AliCloudClusterRoleIdentitySpec{
					RoleARN: "acs:ram::1234567890:role/test-role",
					SourceIdentityRef: &infrav1.AliCloudIdentityReference{
						Name: "controller",
						Kind: infrav1.ControllerIdentityKind,
					},
				},
			}
			newIdentity := oldIdentity.DeepCopy()
			newIdentity.Spec.SessionName = "new-session"

			_, err := w.ValidateUpdate(context.TODO(), oldIdentity, newIdentity)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Context("ValidateDelete", func() {
		It("should always succeed", func() {
			_, err := w.ValidateDelete(context.TODO(), &infrav1.AliCloudClusterRoleIdentity{})
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Context("Default", func() {
		It("should succeed", func() {
			Expect(w.Default(context.TODO(), &infrav1.AliCloudClusterRoleIdentity{})).To(Succeed())
		})
	})
})
