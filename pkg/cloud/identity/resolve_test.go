package identity

import (
	"context"
	"os"
	"testing"

	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud"
)

type testSessionMeta struct {
	cluster *infrav1.AliCloudCluster
}

func (m *testSessionMeta) Namespace() string {
	return m.cluster.Namespace
}

func (m *testSessionMeta) InfraClusterName() string {
	return m.cluster.Name
}

func (m *testSessionMeta) InfraCluster() cloud.ClusterObject {
	return m.cluster
}

func (m *testSessionMeta) IdentityRef() *infrav1.AliCloudIdentityReference {
	return m.cluster.Spec.IdentityRef
}

func (m *testSessionMeta) ControllerName() string {
	return "test"
}

func schemeWithInfra(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	g := NewWithT(t)
	g.Expect(infrav1.AddToScheme(s)).To(Succeed())
	g.Expect(corev1.AddToScheme(s)).To(Succeed())
	return s
}

func TestResolveOpenAPIConfig_ControllerDeniedWhenAllowedNamespacesNil(t *testing.T) {
	g := NewWithT(t)
	scheme := schemeWithInfra(t)

	controllerID := &infrav1.AliCloudClusterControllerIdentity{
		ObjectMeta: metav1.ObjectMeta{Name: infrav1.AliCloudClusterControllerIdentityName},
		Spec: infrav1.AliCloudClusterControllerIdentitySpec{
			AliCloudClusterIdentitySpec: infrav1.AliCloudClusterIdentitySpec{AllowedNamespaces: nil},
		},
	}
	k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(controllerID).Build()

	acc := &infrav1.AliCloudCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "infra", Namespace: "default"},
		Spec: infrav1.AliCloudClusterSpec{
			Region: "cn-hangzhou",
			IdentityRef: &infrav1.AliCloudIdentityReference{
				Kind: infrav1.ControllerIdentityKind,
				Name: infrav1.AliCloudClusterControllerIdentityName,
			},
		},
	}
	meta := &testSessionMeta{cluster: acc}

	_, err := ResolveOpenAPIConfig(context.Background(), k8sClient, meta, "cn-hangzhou")
	g.Expect(err).To(HaveOccurred())
	g.Expect(err.Error()).To(ContainSubstring("not permitted"))
}

func TestResolveOpenAPIConfig_ControllerSuccessWithEnv(t *testing.T) {
	g := NewWithT(t)
	scheme := schemeWithInfra(t)

	allowed := infrav1.AllowedNamespaces{}
	controllerID := &infrav1.AliCloudClusterControllerIdentity{
		ObjectMeta: metav1.ObjectMeta{Name: infrav1.AliCloudClusterControllerIdentityName},
		Spec: infrav1.AliCloudClusterControllerIdentitySpec{
			AliCloudClusterIdentitySpec: infrav1.AliCloudClusterIdentitySpec{AllowedNamespaces: &allowed},
		},
	}
	k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(controllerID).Build()

	acc := &infrav1.AliCloudCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "infra", Namespace: "default"},
		Spec: infrav1.AliCloudClusterSpec{
			Region: "cn-hangzhou",
			IdentityRef: &infrav1.AliCloudIdentityReference{
				Kind: infrav1.ControllerIdentityKind,
				Name: infrav1.AliCloudClusterControllerIdentityName,
			},
		},
	}
	meta := &testSessionMeta{cluster: acc}

	origAK := os.Getenv(envAccessKeyID)
	origSK := os.Getenv(envAccessKeySecret)
	defer func() {
		_ = os.Setenv(envAccessKeyID, origAK)
		_ = os.Setenv(envAccessKeySecret, origSK)
	}()
	_ = os.Setenv(envAccessKeyID, "ak-test")
	_ = os.Setenv(envAccessKeySecret, "sk-test")

	cfg, err := ResolveOpenAPIConfig(context.Background(), k8sClient, meta, "cn-hangzhou")
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(cfg).NotTo(BeNil())
	g.Expect(*cfg.RegionId).To(Equal("cn-hangzhou"))
}

func TestResolveOpenAPIConfig_ControllerUsesECSMetadataRoleNameFromCR(t *testing.T) {
	g := NewWithT(t)
	scheme := schemeWithInfra(t)

	allowed := infrav1.AllowedNamespaces{}
	controllerID := &infrav1.AliCloudClusterControllerIdentity{
		ObjectMeta: metav1.ObjectMeta{Name: infrav1.AliCloudClusterControllerIdentityName},
		Spec: infrav1.AliCloudClusterControllerIdentitySpec{
			AliCloudClusterIdentitySpec: infrav1.AliCloudClusterIdentitySpec{AllowedNamespaces: &allowed},
			ECSMetadataRoleName:         "capali-mgmt-ecs-role",
		},
	}
	k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(controllerID).Build()

	acc := &infrav1.AliCloudCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "infra", Namespace: "default"},
		Spec: infrav1.AliCloudClusterSpec{
			Region: "cn-hangzhou",
			IdentityRef: &infrav1.AliCloudIdentityReference{
				Kind: infrav1.ControllerIdentityKind,
				Name: infrav1.AliCloudClusterControllerIdentityName,
			},
		},
	}
	meta := &testSessionMeta{cluster: acc}

	origAK := os.Getenv(envAccessKeyID)
	origSK := os.Getenv(envAccessKeySecret)
	defer func() {
		_ = os.Setenv(envAccessKeyID, origAK)
		_ = os.Setenv(envAccessKeySecret, origSK)
	}()
	_ = os.Unsetenv(envAccessKeyID)
	_ = os.Unsetenv(envAccessKeySecret)

	cfg, err := ResolveOpenAPIConfig(context.Background(), k8sClient, meta, "cn-hangzhou")
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(cfg).NotTo(BeNil())
	g.Expect(cfg.Credential).NotTo(BeNil())
	g.Expect(*cfg.RegionId).To(Equal("cn-hangzhou"))
}

func TestResolveOpenAPIConfig_StaticIdentity(t *testing.T) {
	g := NewWithT(t)
	scheme := schemeWithInfra(t)

	allowed := infrav1.AllowedNamespaces{}
	staticID := &infrav1.AliCloudClusterStaticIdentity{
		ObjectMeta: metav1.ObjectMeta{Name: "corp"},
		Spec: infrav1.AliCloudClusterStaticIdentitySpec{
			AliCloudClusterIdentitySpec: infrav1.AliCloudClusterIdentitySpec{AllowedNamespaces: &allowed},
			SecretRef:                   "ali-creds",
		},
	}
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "ali-creds", Namespace: "capali-system"},
		Data: map[string][]byte{
			"accessKeyId":     []byte("static-ak"),
			"accessKeySecret": []byte("static-sk"),
		},
	}
	k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(staticID, secret).Build()

	acc := &infrav1.AliCloudCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "infra", Namespace: "default"},
		Spec: infrav1.AliCloudClusterSpec{
			Region: "cn-hangzhou",
			IdentityRef: &infrav1.AliCloudIdentityReference{
				Kind: infrav1.ClusterStaticIdentityKind,
				Name: "corp",
			},
		},
	}
	meta := &testSessionMeta{cluster: acc}

	cfg, err := ResolveOpenAPIConfig(context.Background(), k8sClient, meta, "cn-hangzhou")
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(*cfg.AccessKeyId).To(Equal("static-ak"))
	g.Expect(*cfg.AccessKeySecret).To(Equal("static-sk"))
}

func TestStaticKeysFromSecretVariants(t *testing.T) {
	g := NewWithT(t)
	ak, sk, tok, err := staticKeysFromSecret(map[string][]byte{
		"AccessKeyID":     []byte("A"),
		"SecretAccessKey": []byte("S"),
		"SessionToken":    []byte("T"),
	})
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(ak).To(Equal("A"))
	g.Expect(sk).To(Equal("S"))
	g.Expect(tok).To(Equal("T"))
}

func TestIsClusterPermittedToUsePrincipal(t *testing.T) {
	g := NewWithT(t)
	k8sClient := fake.NewClientBuilder().Build()

	ok, err := isClusterPermittedToUsePrincipal(k8sClient, nil, "default")
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(ok).To(BeFalse())

	empty := infrav1.AllowedNamespaces{}
	ok, err = isClusterPermittedToUsePrincipal(k8sClient, &empty, "default")
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(ok).To(BeTrue())

	list := infrav1.AllowedNamespaces{NamespaceList: []string{"other"}}
	ok, err = isClusterPermittedToUsePrincipal(k8sClient, &list, "default")
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(ok).To(BeFalse())
}
