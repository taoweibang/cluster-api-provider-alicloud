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

package unmanaged

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/cluster-api/test/framework"
	"sigs.k8s.io/cluster-api/test/framework/clusterctl"
	crclient "sigs.k8s.io/controller-runtime/pkg/client"

	"sigs.k8s.io/cluster-api-provider-alicloud/v2/test/e2e/shared"
)

var _ = ginkgo.Context("[unmanaged] [cluster]", func() {
	var (
		ctx       context.Context
		namespace *corev1.Namespace
		specName  = "k8s-capali-e2e"
	)

	ginkgo.BeforeEach(func() {
		ctx = context.TODO()
		Expect(e2eCtx.Environment.BootstrapClusterProxy).ToNot(BeNil(), "Invalid argument. BootstrapClusterProxy can't be nil")
		Expect(e2eCtx.E2EConfig).ToNot(BeNil(), "Invalid argument. e2eConfig can't be nil when calling %s spec", specName)
		Expect(e2eCtx.E2EConfig.Variables).To(HaveKey(shared.KubernetesVersion))

		namespace = shared.SetupSpecNamespace(ctx, specName, e2eCtx)
	})

	ginkgo.AfterEach(func() {
		shared.DumpSpecResourcesAndCleanup(ctx, specName, namespace, e2eCtx)
	})

	ginkgo.Describe("Workload cluster with  alicloud CCM + Cilium + ArgoCD App of Apps", func() {
		ginkgo.It("should deploy cluster with  alicloud CCM, Cilium CNI and ArgoCD managing platform apps", func() {
			clusterName := fmt.Sprintf("%s-cluster", specName)

			ginkgo.By("Generating and applying the cluster template")
			workloadClusterTemplate := clusterctl.ConfigCluster(ctx, clusterctl.ConfigClusterInput{
				LogFolder:                filepath.Join(e2eCtx.Settings.ArtifactFolder, "clusters", e2eCtx.Environment.BootstrapClusterProxy.GetName()),
				ClusterctlConfigPath:     e2eCtx.Environment.ClusterctlConfigPath,
				KubeconfigPath:           e2eCtx.Environment.BootstrapClusterProxy.GetKubeconfigPath(),
				InfrastructureProvider:   clusterctl.DefaultInfrastructureProvider,
				Flavor:                   shared.ArgoCDFlavor,
				Namespace:                namespace.Name,
				ClusterName:              clusterName,
				KubernetesVersion:        e2eCtx.E2EConfig.MustGetVariable(shared.KubernetesVersion),
				ControlPlaneMachineCount: ptr(int64(1)),
				WorkerMachineCount:       ptr(int64(1)),
			})
			Expect(workloadClusterTemplate).ToNot(BeNil(), "Failed to get the cluster template")

			ginkgo.By("Applying the workload cluster template to the management cluster")
			Expect(e2eCtx.Environment.BootstrapClusterProxy.CreateOrUpdate(ctx, workloadClusterTemplate)).To(Succeed())

			mgmtClient := e2eCtx.Environment.BootstrapClusterProxy.GetClient()

			ginkgo.By("Waiting for the cluster to become available")
			cluster := framework.DiscoveryAndWaitForCluster(ctx, framework.DiscoveryAndWaitForClusterInput{
				Getter:    mgmtClient,
				Namespace: namespace.Name,
				Name:      clusterName,
			}, e2eCtx.E2EConfig.GetIntervals(specName, "wait-cluster")...)
			Expect(cluster).NotTo(BeNil())

			ginkgo.By("Waiting for worker machines to be provisioned")
			framework.DiscoveryAndWaitForMachineDeployments(ctx, framework.DiscoveryAndWaitForMachineDeploymentsInput{
				Cluster: cluster,
				Lister:  mgmtClient,
			}, e2eCtx.E2EConfig.GetIntervals(specName, "wait-worker-nodes")...)

			ginkgo.By("Getting the workload cluster proxy")
			workloadClusterProxy := e2eCtx.Environment.BootstrapClusterProxy.GetWorkloadCluster(ctx, namespace.Name, clusterName)
			workloadClient := workloadClusterProxy.GetClient()

			ginkgo.By("Verifying Cilium pods are running in kube-system")
			Eventually(func() bool {
				return hasRunningPods(ctx, workloadClient, "kube-system", "app.kubernetes.io/name=cilium-agent")
			}, e2eCtx.E2EConfig.GetIntervals(specName, "wait-helmrelease-ready")...).Should(BeTrue(),
				"Cilium agent pods should be running in kube-system")

			ginkgo.By("Verifying the CCM is running (ClusterResourceSet)")
			Eventually(func() bool {
				return hasRunningPods(ctx, workloadClient, "kube-system", "app=cloud-controller-manager")
			}, e2eCtx.E2EConfig.GetIntervals(specName, "wait-helmrelease-ready")...).Should(BeTrue(),
				"Alibaba Cloud CCM should be running in kube-system")

			ginkgo.By("Verifying ArgoCD server is running")
			Eventually(func() bool {
				return hasRunningDeployment(ctx, workloadClient, "argocd", "argocd-server")
			}, e2eCtx.E2EConfig.GetIntervals(specName, "wait-helmrelease-ready")...).Should(BeTrue(),
				"ArgoCD server should be running in argocd namespace")

			ginkgo.By("Verifying ArgoCD Application resources are created (App of Apps)")
			Eventually(func() bool {
				return hasArgoCDApplication(ctx, workloadClient, "argocd", "kube-prometheus-stack")
			}, e2eCtx.E2EConfig.GetIntervals(specName, "wait-argocd-apps")...).Should(BeTrue(),
				"ArgoCD Application 'kube-prometheus-stack' should exist")

			Eventually(func() bool {
				return hasArgoCDApplication(ctx, workloadClient, "argocd", "ingress-nginx")
			}, e2eCtx.E2EConfig.GetIntervals(specName, "wait-argocd-apps")...).Should(BeTrue(),
				"ArgoCD Application 'ingress-nginx' should exist")

			Eventually(func() bool {
				return hasArgoCDApplication(ctx, workloadClient, "argocd", "alibaba-cloud-csi-driver")
			}, e2eCtx.E2EConfig.GetIntervals(specName, "wait-argocd-apps")...).Should(BeTrue(),
				"ArgoCD Application 'alibaba-cloud-csi-driver' should exist")

			ginkgo.By("Verifying kube-prometheus-stack is deployed in monitoring namespace")
			Eventually(func() bool {
				return hasRunningDeployment(ctx, workloadClient, "monitoring", "kube-prometheus-stack-operator") ||
					hasRunningDeployment(ctx, workloadClient, "monitoring", "kube-prometheus-stack-kube-prom-operator")
			}, e2eCtx.E2EConfig.GetIntervals(specName, "wait-argocd-apps")...).Should(BeTrue(),
				"Prometheus operator should be running in monitoring namespace")

			ginkgo.By("Verifying ingress-nginx controller is deployed")
			Eventually(func() bool {
				return hasRunningDeployment(ctx, workloadClient, "ingress-nginx", "ingress-nginx-controller")
			}, e2eCtx.E2EConfig.GetIntervals(specName, "wait-argocd-apps")...).Should(BeTrue(),
				"Ingress NGINX controller should be running in ingress-nginx namespace")

			ginkgo.By("Verifying alibaba-cloud-csi-driver is deployed")
			Eventually(func() bool {
				return hasRunningPods(ctx, workloadClient, "kube-system", "app=csi-plugin") ||
					hasRunningPods(ctx, workloadClient, "kube-system", "app.kubernetes.io/name=alibaba-cloud-csi-driver")
			}, e2eCtx.E2EConfig.GetIntervals(specName, "wait-argocd-apps")...).Should(BeTrue(),
				"alibaba-cloud-csi-driver should be running in kube-system")

			_ = mgmtClient
		})
	})
})

func hasRunningPods(ctx context.Context, c crclient.Client, namespace, labelSelector string) bool {
	podList := &corev1.PodList{}
	labels, err := metav1.ParseToLabelSelector(labelSelector)
	if err != nil {
		return false
	}
	selector, err := metav1.LabelSelectorAsSelector(labels)
	if err != nil {
		return false
	}
	if err := c.List(ctx, podList, crclient.InNamespace(namespace), crclient.MatchingLabelsSelector{Selector: selector}); err != nil {
		return false
	}
	if len(podList.Items) == 0 {
		return false
	}
	for _, pod := range podList.Items {
		if pod.Status.Phase != corev1.PodRunning {
			return false
		}
	}
	return true
}

func hasRunningDeployment(ctx context.Context, c crclient.Client, namespace, name string) bool {
	deploy := &appsv1.Deployment{}
	if err := c.Get(ctx, crclient.ObjectKey{Namespace: namespace, Name: name}, deploy); err != nil {
		return false
	}
	return deploy.Status.ReadyReplicas > 0 && deploy.Status.ReadyReplicas == *deploy.Spec.Replicas
}

func hasArgoCDApplication(ctx context.Context, c crclient.Client, namespace, name string) bool {
	app := &unstructured.Unstructured{}
	app.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "argoproj.io",
		Version: "v1alpha1",
		Kind:    "Application",
	})
	if err := c.Get(ctx, crclient.ObjectKey{Namespace: namespace, Name: name}, app); err != nil {
		return false
	}
	return true
}

func ptr[T any](v T) *T {
	return &v
}
