package webhooks_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/webhooks"
)

var _ = Describe("AliCloudCluster Webhook", func() {
	var w *webhooks.AliCloudClusterWebhook

	BeforeEach(func() {
		w = &webhooks.AliCloudClusterWebhook{}
	})

	Context("ValidateCreate", func() {
		It("should reject cluster with empty region", func() {
			cluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec:       infrav1.AliCloudClusterSpec{},
			}
			_, err := w.ValidateCreate(context.TODO(), cluster)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("region"))
		})

		It("should accept valid cluster", func() {
			cluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec: infrav1.AliCloudClusterSpec{
					Region: "cn-hangzhou",
				},
			}
			_, err := w.ValidateCreate(context.TODO(), cluster)
			Expect(err).NotTo(HaveOccurred())
		})

		It("should reject cluster with invalid additional tags", func() {
			cluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec: infrav1.AliCloudClusterSpec{
					Region:         "cn-hangzhou",
					AdditionalTags: infrav1.Tags{"acs:reserved": "bad"},
				},
			}
			_, err := w.ValidateCreate(context.TODO(), cluster)
			Expect(err).To(HaveOccurred())
		})

		It("should reject bastion with conflicting settings", func() {
			cluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec: infrav1.AliCloudClusterSpec{
					Region: "cn-hangzhou",
					Bastion: infrav1.Bastion{
						Enabled:             true,
						DisableIngressRules: true,
						AllowedCIDRBlocks:   infrav1.CidrBlocks{"0.0.0.0/0"},
					},
				},
			}
			_, err := w.ValidateCreate(context.TODO(), cluster)
			Expect(err).To(HaveOccurred())
		})
	})

	Context("ValidateUpdate", func() {
		It("should reject clearing identityRef once set", func() {
			oldCluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec: infrav1.AliCloudClusterSpec{
					Region: "cn-hangzhou",
					IdentityRef: &infrav1.AliCloudIdentityReference{
						Kind: infrav1.ControllerIdentityKind,
						Name: infrav1.AliCloudClusterControllerIdentityName,
					},
				},
			}
			newCluster := oldCluster.DeepCopy()
			newCluster.Spec.IdentityRef = nil

			_, err := w.ValidateUpdate(context.TODO(), oldCluster, newCluster)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("identityRef"))
		})

		It("should reject region change", func() {
			oldCluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec:       infrav1.AliCloudClusterSpec{Region: "cn-hangzhou"},
			}
			newCluster := oldCluster.DeepCopy()
			newCluster.Spec.Region = "cn-shanghai"

			_, err := w.ValidateUpdate(context.TODO(), oldCluster, newCluster)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("immutable"))
		})

		It("should reject VPC ID change when previously set", func() {
			oldCluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec: infrav1.AliCloudClusterSpec{
					Region:      "cn-hangzhou",
					NetworkSpec: infrav1.NetworkSpec{VPC: infrav1.VPCSpec{ID: "vpc-123"}},
				},
			}
			newCluster := oldCluster.DeepCopy()
			newCluster.Spec.NetworkSpec.VPC.ID = "vpc-456"

			_, err := w.ValidateUpdate(context.TODO(), oldCluster, newCluster)
			Expect(err).To(HaveOccurred())
		})

		It("should accept valid update", func() {
			oldCluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec:       infrav1.AliCloudClusterSpec{Region: "cn-hangzhou"},
			}
			newCluster := oldCluster.DeepCopy()
			newCluster.Spec.AdditionalTags = infrav1.Tags{"env": "test"}

			_, err := w.ValidateUpdate(context.TODO(), oldCluster, newCluster)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Context("ValidateDelete", func() {
		It("should always succeed", func() {
			_, err := w.ValidateDelete(context.TODO(), &infrav1.AliCloudCluster{})
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Context("Default", func() {
		It("should set defaults on the cluster", func() {
			cluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec:       infrav1.AliCloudClusterSpec{Region: "cn-hangzhou"},
			}
			Expect(w.Default(context.TODO(), cluster)).To(Succeed())
			Expect(cluster.Spec.ControlPlaneLoadBalancer).NotTo(BeNil())
		})

		It("should default identityRef to controller identity default", func() {
			cluster := &infrav1.AliCloudCluster{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "default"},
				Spec:       infrav1.AliCloudClusterSpec{Region: "cn-hangzhou"},
			}
			Expect(w.Default(context.TODO(), cluster)).To(Succeed())
			Expect(cluster.Spec.IdentityRef).NotTo(BeNil())
			Expect(cluster.Spec.IdentityRef.Kind).To(Equal(infrav1.ControllerIdentityKind))
			Expect(cluster.Spec.IdentityRef.Name).To(Equal(infrav1.AliCloudClusterControllerIdentityName))
		})
	})
})
