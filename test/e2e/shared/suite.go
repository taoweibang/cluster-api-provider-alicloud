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
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/yaml"

	"sigs.k8s.io/cluster-api/cmd/clusterctl/client/config"
	"sigs.k8s.io/cluster-api/test/framework"
	"sigs.k8s.io/cluster-api/test/framework/bootstrap"
	"sigs.k8s.io/cluster-api/test/framework/clusterctl"
)

type synchronizedBeforeTestSuiteConfig struct {
	ArtifactFolder       string               `json:"artifactFolder,omitempty"`
	ConfigPath           string               `json:"configPath,omitempty"`
	ClusterctlConfigPath string               `json:"clusterctlConfigPath,omitempty"`
	KubeconfigPath       string               `json:"kubeconfigPath,omitempty"`
	E2EConfig            clusterctl.E2EConfig  `json:"e2eConfig,omitempty"`
}

// Node1BeforeSuite is the common setup on the first ginkgo node before the test suite runs.
func Node1BeforeSuite(e2eCtx *E2EContext) []byte {
	flag.Parse()
	Expect(e2eCtx.Settings.ConfigPath).To(BeAnExistingFile(), "Invalid test suite argument. configPath should be an existing file.")
	Expect(os.MkdirAll(e2eCtx.Settings.ArtifactFolder, 0o750)).To(Succeed(), "Invalid test suite argument. Can't create artifacts-folder %q", e2eCtx.Settings.ArtifactFolder)

	By(fmt.Sprintf("Loading the e2e test configuration from %q", e2eCtx.Settings.ConfigPath))
	e2eCtx.E2EConfig = LoadE2EConfig(e2eCtx.Settings.ConfigPath)
	e2eCtx.StartOfSuite = time.Now()

	By(fmt.Sprintf("Creating a clusterctl local repository into %q", e2eCtx.Settings.ArtifactFolder))
	e2eCtx.Environment.ClusterctlConfigPath = createClusterctlLocalRepository(e2eCtx, filepath.Join(e2eCtx.Settings.ArtifactFolder, "repository"))

	By("Setting up the bootstrap cluster")
	e2eCtx.Environment.BootstrapClusterProvider, e2eCtx.Environment.BootstrapClusterProxy = setupBootstrapCluster(
		e2eCtx.E2EConfig, e2eCtx.Environment.Scheme, e2eCtx.Settings.UseExistingCluster,
	)

	By("Initializing the bootstrap cluster")
	initBootstrapCluster(e2eCtx)

	By("Ensuring AliCloud manager credentials are available to the controller")
	EnsureManagerCredentialsSecret(context.TODO(), e2eCtx.Environment.BootstrapClusterProxy.GetClient())
	restartControllerManager(e2eCtx)

	By("Creating AliCloudClusterControllerIdentity singleton")
	CreateAliCloudClusterControllerIdentity(e2eCtx.Environment.BootstrapClusterProxy.GetClient())

	conf := synchronizedBeforeTestSuiteConfig{
		ArtifactFolder:       e2eCtx.Settings.ArtifactFolder,
		ConfigPath:           e2eCtx.Settings.ConfigPath,
		ClusterctlConfigPath: e2eCtx.Environment.ClusterctlConfigPath,
		KubeconfigPath:       e2eCtx.Environment.BootstrapClusterProxy.GetKubeconfigPath(),
		E2EConfig:            *e2eCtx.E2EConfig,
	}

	data, err := yaml.Marshal(conf)
	Expect(err).NotTo(HaveOccurred())
	return data
}

// AllNodesBeforeSuite is the common setup on each ginkgo parallel node before the test suite runs.
func AllNodesBeforeSuite(e2eCtx *E2EContext, data []byte) {
	conf := &synchronizedBeforeTestSuiteConfig{}
	err := yaml.UnmarshalStrict(data, conf)
	Expect(err).NotTo(HaveOccurred())

	e2eCtx.Settings.ArtifactFolder = conf.ArtifactFolder
	e2eCtx.Settings.ConfigPath = conf.ConfigPath
	e2eCtx.Environment.ClusterctlConfigPath = conf.ClusterctlConfigPath
	e2eCtx.Environment.BootstrapClusterProxy = framework.NewClusterProxy("bootstrap", conf.KubeconfigPath, e2eCtx.Environment.Scheme)
	e2eCtx.E2EConfig = &conf.E2EConfig

	SetEnvVar("EXP_CLUSTER_RESOURCE_SET", "true", false)
}

// Node1AfterSuite is cleanup that runs on the first ginkgo node after the test suite finishes.
func Node1AfterSuite(e2eCtx *E2EContext) {
	By("Tearing down the management cluster")
	if !e2eCtx.Settings.SkipCleanup {
		tearDown(e2eCtx.Environment.BootstrapClusterProvider, e2eCtx.Environment.BootstrapClusterProxy)
	}
}

// AllNodesAfterSuite is cleanup that runs on all ginkgo parallel nodes after the test suite finishes.
func AllNodesAfterSuite(e2eCtx *E2EContext) {
	ctx, cancel := context.WithTimeout(context.TODO(), 45*time.Minute)
	defer cancel()
	for k := range e2eCtx.Environment.Namespaces {
		DumpSpecResourcesAndCleanup(ctx, "", k, e2eCtx)
	}
}

func createClusterctlLocalRepository(e2eCtx *E2EContext, repositoryFolder string) string {
	createRepositoryInput := clusterctl.CreateRepositoryInput{
		E2EConfig:        e2eCtx.E2EConfig,
		RepositoryFolder: repositoryFolder,
	}

	clusterctlConfigPath := clusterctl.CreateRepository(context.TODO(), createRepositoryInput)
	Expect(clusterctlConfigPath).To(BeAnExistingFile(), "The clusterctl config file should exist in the repository folder")
	return clusterctlConfigPath
}

func setupBootstrapCluster(config *clusterctl.E2EConfig, scheme *runtime.Scheme, useExistingCluster bool, options ...framework.Option) (bootstrap.ClusterProvider, framework.ClusterProxy) {
	var clusterProvider bootstrap.ClusterProvider
	kubeconfigPath := ""
	if !useExistingCluster {
		clusterProvider = bootstrap.CreateKindBootstrapClusterAndLoadImages(context.TODO(), bootstrap.CreateKindBootstrapClusterAndLoadImagesInput{
			Name:               config.ManagementClusterName,
			RequiresDockerSock: config.HasDockerProvider(),
			Images:             config.Images,
		})
		Expect(clusterProvider).ToNot(BeNil(), "Failed to create a bootstrap cluster")

		kubeconfigPath = clusterProvider.GetKubeconfigPath()
		Expect(kubeconfigPath).To(BeAnExistingFile(), "Expected the kubeconfig file to exist")
	}

	clusterProxy := framework.NewClusterProxy("bootstrap", kubeconfigPath, scheme, options...)
	Expect(clusterProxy).ToNot(BeNil(), "Failed to create a cluster proxy")
	return clusterProvider, clusterProxy
}

func initBootstrapCluster(e2eCtx *E2EContext) {
	clusterctl.InitManagementClusterAndWatchControllerLogs(context.TODO(), clusterctl.InitManagementClusterAndWatchControllerLogsInput{
		ClusterProxy:            e2eCtx.Environment.BootstrapClusterProxy,
		ClusterctlConfigPath:    e2eCtx.Environment.ClusterctlConfigPath,
		CoreProvider:            config.ClusterAPIProviderName,
		InfrastructureProviders: e2eCtx.E2EConfig.InfrastructureProviders(),
		AddonProviders:          []string{"helm"},
		LogFolder:               filepath.Join(e2eCtx.Settings.ArtifactFolder, "clusters", e2eCtx.Environment.BootstrapClusterProxy.GetName()),
	}, e2eCtx.E2EConfig.GetIntervals(e2eCtx.Environment.BootstrapClusterProxy.GetName(), "wait-controllers")...)
}

// restartControllerManager performs a rollout restart of the CAPALI controller
// so the new capali-manager-credentials secret is picked up by the pod env.
func restartControllerManager(e2eCtx *E2EContext) {
	clientSet := e2eCtx.Environment.BootstrapClusterProxy.GetClientSet()
	deploymentsClient := clientSet.AppsV1().Deployments("capali-system")

	ctx, cancel := context.WithTimeout(context.TODO(), 3*time.Minute)
	defer cancel()

	deploy, err := deploymentsClient.Get(ctx, "capali-controller-manager", metav1.GetOptions{})
	if err != nil {
		fmt.Fprintf(GinkgoWriter, "WARNING: could not get capali-controller-manager deployment for restart: %v\n", err)
		return
	}

	if deploy.Spec.Template.Annotations == nil {
		deploy.Spec.Template.Annotations = map[string]string{}
	}
	deploy.Spec.Template.Annotations["kubectl.kubernetes.io/restartedAt"] = time.Now().Format(time.RFC3339)

	_, err = deploymentsClient.Update(ctx, deploy, metav1.UpdateOptions{})
	Expect(err).NotTo(HaveOccurred(), "Failed to restart capali-controller-manager deployment")

	By("Waiting for capali-controller-manager rollout to complete")
	Eventually(func() bool {
		d, err := deploymentsClient.Get(ctx, "capali-controller-manager", metav1.GetOptions{})
		if err != nil {
			return false
		}
		return d.Status.ReadyReplicas == *d.Spec.Replicas &&
			d.Status.UpdatedReplicas == *d.Spec.Replicas
	}, 3*time.Minute, 5*time.Second).Should(BeTrue(), "capali-controller-manager should become ready after restart")
}

func tearDown(clusterProvider bootstrap.ClusterProvider, clusterProxy framework.ClusterProxy) {
	if clusterProxy != nil {
		clusterProxy.Dispose(context.TODO())
	}
	if clusterProvider != nil {
		clusterProvider.Dispose(context.TODO())
	}
}

// LoadE2EConfig loads the e2e test configuration from the given path.
func LoadE2EConfig(configPath string) *clusterctl.E2EConfig {
	configData, err := os.ReadFile(configPath) //nolint:gosec
	Expect(err).ToNot(HaveOccurred(), "Failed to read the e2e test config file")
	Expect(configData).ToNot(BeEmpty(), "The e2e test config file should not be empty")

	e2eConfig := &clusterctl.E2EConfig{}
	Expect(yaml.Unmarshal(configData, e2eConfig)).To(Succeed(), "Failed to convert the e2e test config file to yaml")

	e2eConfig.Defaults()
	e2eConfig.AbsPaths(filepath.Dir(configPath))

	Expect(e2eConfig).ToNot(BeNil(), "Failed to load E2E config from %s", configPath)
	return e2eConfig
}
