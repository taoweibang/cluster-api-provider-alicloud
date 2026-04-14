package v1beta2_test

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

var _ = Describe("Tags", func() {
	Context("Validate", func() {
		It("should accept valid tags", func() {
			tags := infrav1.Tags{"env": "test", "team": "platform"}
			Expect(tags.Validate()).To(Succeed())
		})

		It("should reject tag key exceeding max length", func() {
			longKey := strings.Repeat("k", infrav1.TagMaxKeyLength+1)
			tags := infrav1.Tags{longKey: "value"}
			Expect(tags.Validate()).To(HaveOccurred())
		})

		It("should reject tag value exceeding max length", func() {
			longVal := strings.Repeat("v", infrav1.TagMaxValueLength+1)
			tags := infrav1.Tags{"key": longVal}
			Expect(tags.Validate()).To(HaveOccurred())
		})

		It("should accept tag key at exactly max length", func() {
			exactKey := strings.Repeat("k", infrav1.TagMaxKeyLength)
			tags := infrav1.Tags{exactKey: "value"}
			Expect(tags.Validate()).To(Succeed())
		})

		It("should reject tag key with acs: prefix", func() {
			tags := infrav1.Tags{"acs:reserved": "value"}
			Expect(tags.Validate()).To(HaveOccurred())
		})

		It("should accept tag key without acs: prefix", func() {
			tags := infrav1.Tags{"myacs:key": "value"}
			Expect(tags.Validate()).To(Succeed())
		})
	})

	Context("Equals", func() {
		It("should return true for equal tags", func() {
			t1 := infrav1.Tags{"a": "1", "b": "2"}
			t2 := infrav1.Tags{"a": "1", "b": "2"}
			Expect(t1.Equals(t2)).To(BeTrue())
		})

		It("should return false for different tags", func() {
			t1 := infrav1.Tags{"a": "1"}
			t2 := infrav1.Tags{"a": "2"}
			Expect(t1.Equals(t2)).To(BeFalse())
		})

		It("should return false for different lengths", func() {
			t1 := infrav1.Tags{"a": "1"}
			t2 := infrav1.Tags{"a": "1", "b": "2"}
			Expect(t1.Equals(t2)).To(BeFalse())
		})
	})

	Context("Merge", func() {
		It("should merge tags overriding existing keys", func() {
			t1 := infrav1.Tags{"a": "1", "b": "2"}
			t2 := infrav1.Tags{"b": "3", "c": "4"}
			t1.Merge(t2)
			Expect(t1).To(Equal(infrav1.Tags{"a": "1", "b": "3", "c": "4"}))
		})
	})

	Context("Difference", func() {
		It("should return tags in t1 not in t2", func() {
			t1 := infrav1.Tags{"a": "1", "b": "2", "c": "3"}
			t2 := infrav1.Tags{"a": "1", "c": "3"}
			diff := t1.Difference(t2)
			Expect(diff).To(Equal(infrav1.Tags{"b": "2"}))
		})

		It("should return tags with different values", func() {
			t1 := infrav1.Tags{"a": "1"}
			t2 := infrav1.Tags{"a": "2"}
			diff := t1.Difference(t2)
			Expect(diff).To(Equal(infrav1.Tags{"a": "1"}))
		})
	})

	Context("HasOwned", func() {
		It("should return true when cluster tag is owned", func() {
			tags := infrav1.Tags{infrav1.ClusterKey("test-cluster"): string(infrav1.ResourceLifecycleOwned)}
			Expect(tags.HasOwned("test-cluster")).To(BeTrue())
		})

		It("should return false when cluster tag is shared", func() {
			tags := infrav1.Tags{infrav1.ClusterKey("test-cluster"): string(infrav1.ResourceLifecycleShared)}
			Expect(tags.HasOwned("test-cluster")).To(BeFalse())
		})

		It("should return false when cluster tag is missing", func() {
			tags := infrav1.Tags{}
			Expect(tags.HasOwned("test-cluster")).To(BeFalse())
		})
	})

	Context("GetRole", func() {
		It("should return the role tag value", func() {
			tags := infrav1.Tags{infrav1.NameAliCloudClusterAPIRole: "apiserver"}
			Expect(tags.GetRole()).To(Equal("apiserver"))
		})

		It("should return empty string when role is not set", func() {
			tags := infrav1.Tags{}
			Expect(tags.GetRole()).To(BeEmpty())
		})
	})

	Context("ClusterKey", func() {
		It("should format the cluster key correctly", func() {
			Expect(infrav1.ClusterKey("my-cluster")).To(Equal("kubernetes.io/cluster/my-cluster"))
		})
	})
})
