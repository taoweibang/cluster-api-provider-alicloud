//go:build e2e

/*
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package shared

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	crclient "sigs.k8s.io/controller-runtime/pkg/client"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api/test/framework"
	"sigs.k8s.io/cluster-api/util"
)

// SetEnvVar sets an environment variable in the process, logging the action.
func SetEnvVar(key, value string, private bool) {
	printableValue := "*******"
	if !private {
		printableValue = value
	}
	fmt.Fprintf(GinkgoWriter, time.Now().Format(time.StampMilli)+": INFO: Setting environment variable: key=%s, value=%s\n", key, printableValue)
	os.Setenv(key, value)
}

// SetupSpecNamespace creates a namespace for the test spec.
func SetupSpecNamespace(ctx context.Context, specName string, e2eCtx *E2EContext) *corev1.Namespace {
	By(fmt.Sprintf("Creating a namespace for hosting the %q test spec", specName))
	namespace, cancelWatches := framework.CreateNamespaceAndWatchEvents(ctx, framework.CreateNamespaceAndWatchEventsInput{
		Creator:   e2eCtx.Environment.BootstrapClusterProxy.GetClient(),
		ClientSet: e2eCtx.Environment.BootstrapClusterProxy.GetClientSet(),
		Name:      fmt.Sprintf("%s-%s", specName, util.RandomString(6)),
		LogFolder: filepath.Join(e2eCtx.Settings.ArtifactFolder, "clusters", e2eCtx.Environment.BootstrapClusterProxy.GetName()),
	})

	e2eCtx.Environment.Namespaces[namespace] = cancelWatches
	Expect(e2eCtx.E2EConfig).ToNot(BeNil(), "Invalid argument. e2eConfig can't be nil")
	return namespace
}

// DumpSpecResourcesAndCleanup dumps resources and cleans up the namespace.
func DumpSpecResourcesAndCleanup(ctx context.Context, specName string, namespace *corev1.Namespace, e2eCtx *E2EContext) {
	By(fmt.Sprintf("Dumping all the Cluster API resources in the %q namespace", namespace.Name))
	cancelWatches := e2eCtx.Environment.Namespaces[namespace]
	if !e2eCtx.Settings.SkipCleanup {
		intervals := e2eCtx.E2EConfig.GetIntervals(specName, "wait-delete-cluster")
		By(fmt.Sprintf("Deleting all clusters in the %q namespace", namespace.Name))
		framework.DeleteAllClustersAndWait(ctx, framework.DeleteAllClustersAndWaitInput{
			ClusterProxy:         e2eCtx.Environment.BootstrapClusterProxy,
			ClusterctlConfigPath: e2eCtx.Environment.ClusterctlConfigPath,
			Namespace:            namespace.Name,
			ArtifactFolder:       e2eCtx.Settings.ArtifactFolder,
		}, intervals...)

		By(fmt.Sprintf("Deleting namespace %q used for hosting the %q test spec", namespace.Name, specName))
		framework.DeleteNamespace(ctx, framework.DeleteNamespaceInput{
			Deleter: e2eCtx.Environment.BootstrapClusterProxy.GetClient(),
			Name:    namespace.Name,
		})
	}
	if cancelWatches != nil {
		cancelWatches()
	}
	delete(e2eCtx.Environment.Namespaces, namespace)
}

// EnsureManagerCredentialsSecret creates (or updates) the capali-manager-credentials
// Secret in capali-system from host environment variables so the controller pod can
// authenticate to Alibaba Cloud.
func EnsureManagerCredentialsSecret(ctx context.Context, k8sClient crclient.Client) {
	ak := os.Getenv("ALIBABA_CLOUD_ACCESS_KEY_ID")
	sk := os.Getenv("ALIBABA_CLOUD_ACCESS_KEY_SECRET")
	if ak == "" || sk == "" {
		fmt.Fprintf(GinkgoWriter, "WARNING: No AliCloud credentials found in environment; controller will rely on ECS metadata or pre-existing secret\n")
		return
	}

	By("Creating capali-manager-credentials secret in capali-system")
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "capali-manager-credentials",
			Namespace: "capali-system",
		},
		StringData: map[string]string{
			"accessKeyID":     ak,
			"accessKeySecret": sk,
		},
	}
	err := k8sClient.Create(ctx, secret)
	if err != nil {
		existing := &corev1.Secret{}
		if getErr := k8sClient.Get(ctx, crclient.ObjectKeyFromObject(secret), existing); getErr == nil {
			existing.StringData = secret.StringData
			err = k8sClient.Update(ctx, existing)
		}
	}
	Expect(err).NotTo(HaveOccurred(), "Failed to create/update capali-manager-credentials secret")
}

// CreateAliCloudClusterControllerIdentity creates the singleton AliCloudClusterControllerIdentity
// required by the CAPALI controller to resolve credentials.
func CreateAliCloudClusterControllerIdentity(k8sClient crclient.Client) {
	By("Creating AliCloudClusterControllerIdentity")
	identity := &infrav1.AliCloudClusterControllerIdentity{
		TypeMeta: metav1.TypeMeta{
			APIVersion: infrav1.GroupVersion.String(),
			Kind:       "AliCloudClusterControllerIdentity",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name: "default",
		},
		Spec: infrav1.AliCloudClusterControllerIdentitySpec{
			AliCloudClusterIdentitySpec: infrav1.AliCloudClusterIdentitySpec{
				AllowedNamespaces: &infrav1.AllowedNamespaces{},
			},
		},
	}
	err := k8sClient.Create(context.TODO(), identity)
	if err != nil {
		fmt.Fprintf(GinkgoWriter, "INFO: AliCloudClusterControllerIdentity creation returned: %v (may already exist)\n", err)
	}
}

