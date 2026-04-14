package tags

import (
	"testing"

	"github.com/alibabacloud-go/tea/tea"
	. "github.com/onsi/gomega"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

func TestBuild(t *testing.T) {
	g := NewWithT(t)

	tags := Build(BuildParams{
		ClusterName: "test-cluster",
		Lifecycle:   infrav1.ResourceLifecycleOwned,
		Name:        tea.String("my-resource"),
		Role:        tea.String("apiserver"),
		Additional:  infrav1.Tags{"env": "prod"},
	})

	g.Expect(tags).To(HaveKeyWithValue(infrav1.ClusterKey("test-cluster"), string(infrav1.ResourceLifecycleOwned)))
	g.Expect(tags).To(HaveKeyWithValue(infrav1.NameAliCloudProviderOwned, string(infrav1.ResourceLifecycleOwned)))
	g.Expect(tags).To(HaveKeyWithValue(infrav1.NameAliCloudClusterAPIRole, "apiserver"))
	g.Expect(tags).To(HaveKeyWithValue("Name", "my-resource"))
	g.Expect(tags).To(HaveKeyWithValue("env", "prod"))
}

func TestBuildMinimal(t *testing.T) {
	g := NewWithT(t)

	tags := Build(BuildParams{
		ClusterName: "minimal",
		Lifecycle:   infrav1.ResourceLifecycleShared,
	})

	g.Expect(tags).To(HaveKeyWithValue(infrav1.ClusterKey("minimal"), string(infrav1.ResourceLifecycleShared)))
	g.Expect(tags).NotTo(HaveKey("Name"))
	g.Expect(tags).NotTo(HaveKey(infrav1.NameAliCloudClusterAPIRole))
}

func TestBuildAdditionalOverrides(t *testing.T) {
	g := NewWithT(t)

	tags := Build(BuildParams{
		ClusterName: "cluster",
		Lifecycle:   infrav1.ResourceLifecycleOwned,
		Additional:  infrav1.Tags{infrav1.NameAliCloudProviderOwned: "custom-override"},
	})

	g.Expect(tags[infrav1.NameAliCloudProviderOwned]).To(Equal("custom-override"))
}

func TestEnsureTags(t *testing.T) {
	g := NewWithT(t)

	existing := infrav1.Tags{"a": "1", "b": "2"}
	desired := infrav1.Tags{"a": "1", "b": "3", "c": "4"}

	toApply := EnsureTags(existing, desired)
	g.Expect(toApply).To(HaveLen(2))
	g.Expect(toApply).To(HaveKeyWithValue("b", "3"))
	g.Expect(toApply).To(HaveKeyWithValue("c", "4"))
}

func TestEnsureTagsNoChanges(t *testing.T) {
	g := NewWithT(t)

	existing := infrav1.Tags{"a": "1", "b": "2"}
	desired := infrav1.Tags{"a": "1", "b": "2"}

	toApply := EnsureTags(existing, desired)
	g.Expect(toApply).To(BeEmpty())
}
