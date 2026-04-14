package v1beta2

import (
	"testing"

	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestSetDefaultsAliCloudClusterIdentityRef(t *testing.T) {
	g := NewWithT(t)

	c := &AliCloudCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "c", Namespace: "ns"},
		Spec:       AliCloudClusterSpec{Region: "cn-hangzhou"},
	}
	SetDefaultsAliCloudCluster(c)
	g.Expect(c.Spec.IdentityRef).NotTo(BeNil())
	g.Expect(c.Spec.IdentityRef.Kind).To(Equal(ControllerIdentityKind))
	g.Expect(c.Spec.IdentityRef.Name).To(Equal(AliCloudClusterControllerIdentityName))
}
