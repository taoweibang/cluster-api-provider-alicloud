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

// Package controller implements `clusteralicloudadm controller` subcommands.
package controller

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

const (
	restartedAtAnnotation = "kubectl.kubernetes.io/restartedAt"
)

type kubeFlags struct {
	kubeconfig string
	namespace  string
}

func addKubeFlags(cmd *cobra.Command, f *kubeFlags) {
	cmd.Flags().StringVar(&f.kubeconfig, "kubeconfig", "",
		"Path to kubeconfig (empty = in-cluster or $KUBECONFIG)")
	cmd.Flags().StringVar(&f.namespace, "namespace", "capali-system",
		"Namespace where CAPALI runs")
}

func newKubeClient(kubeconfigPath string) (*kubernetes.Clientset, error) {
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	if kubeconfigPath != "" {
		loadingRules.ExplicitPath = kubeconfigPath
	}
	clientConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		loadingRules,
		&clientcmd.ConfigOverrides{},
	)
	restConfig, err := clientConfig.ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("build kubeconfig: %w", err)
	}
	return kubernetes.NewForConfig(restConfig)
}

// RootCmd returns the `clusteralicloudadm controller` command tree.
func RootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "controller [command]",
		Short: "Manage CAPALI controller credentials and rollout on the management cluster",
		Long: `Commands to migrate the management cluster from static credentials to
ECS instance RAM role credentials (CAPA-style "IAM roles in management cluster").

After attaching a RAM role to the ECS instances that host the management cluster
control-plane nodes (policy class: bootstrap ram print-policy --type reconcile),
zero the manager secret and restart the controller so it uses the ECS metadata
service for OpenAPI credentials.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
		SilenceUsage: true,
	}
	cmd.AddCommand(zeroCredentialsCmd())
	cmd.AddCommand(rolloutControllerCmd())
	return cmd
}

func zeroCredentialsCmd() *cobra.Command {
	var f kubeFlags
	var secretName string

	cmd := &cobra.Command{
		Use:   "zero-credentials",
		Short: "Clear static keys in the CAPALI manager credentials Secret",
		Long: `Patches capali-manager-credentials (by default) so accessKeyID and accessKeySecret
are empty. The controller Deployment should be restarted afterward (see rollout-controller).

Requires a RAM role attached to the ECS instance(s) hosting the management cluster
control plane, with CAPALI reconciliation permissions (see bootstrap ram print-policy
--type reconcile), and AliCloudClusterControllerIdentity defaulting to controller
identity with empty env creds.`,
		RunE: func(_ *cobra.Command, _ []string) error {
			clientset, err := newKubeClient(f.kubeconfig)
			if err != nil {
				return err
			}
			ctx := context.Background()
			sec, err := clientset.CoreV1().Secrets(f.namespace).Get(ctx, secretName, metav1.GetOptions{})
			if err != nil {
				return fmt.Errorf("get secret %s/%s: %w", f.namespace, secretName, err)
			}
			if sec.Data == nil {
				sec.Data = map[string][]byte{}
			}
			// Keys used by config/manager/manager.yaml secretKeyRef and drill scripts.
			for _, k := range []string{
				"accessKeyID",
				"accessKeySecret",
				"ALIBABA_CLOUD_ACCESS_KEY_ID",
				"ALIBABA_CLOUD_ACCESS_KEY_SECRET",
			} {
				sec.Data[k] = []byte("")
			}
			if _, err := clientset.CoreV1().Secrets(f.namespace).Update(ctx, sec, metav1.UpdateOptions{}); err != nil {
				return fmt.Errorf("update secret %s/%s: %w", f.namespace, secretName, err)
			}
			fmt.Printf("Cleared credential keys in Secret %s/%s.\n", f.namespace, secretName)
			return nil
		},
	}
	addKubeFlags(cmd, &f)
	cmd.Flags().StringVar(&secretName, "secret-name", "capali-manager-credentials",
		"Name of the Secret holding manager AliCloud keys")
	return cmd
}

func rolloutControllerCmd() *cobra.Command {
	var f kubeFlags
	var deploymentName string

	cmd := &cobra.Command{
		Use:   "rollout-controller",
		Short: "Restart the CAPALI controller Deployment to pick up credential changes",
		Long: `Sets kubectl.kubernetes.io/restartedAt on the controller pod template so pods roll
and reload environment from the Secret (e.g. after zero-credentials).`,
		RunE: func(_ *cobra.Command, _ []string) error {
			clientset, err := newKubeClient(f.kubeconfig)
			if err != nil {
				return err
			}
			ctx := context.Background()
			dep, err := clientset.AppsV1().Deployments(f.namespace).Get(ctx, deploymentName, metav1.GetOptions{})
			if err != nil {
				return fmt.Errorf("get deployment %s/%s: %w", f.namespace, deploymentName, err)
			}
			if dep.Spec.Template.Annotations == nil {
				dep.Spec.Template.Annotations = map[string]string{}
			}
			dep.Spec.Template.Annotations[restartedAtAnnotation] = time.Now().Format(time.RFC3339)
			if _, err := clientset.AppsV1().Deployments(f.namespace).Update(ctx, dep, metav1.UpdateOptions{}); err != nil {
				return fmt.Errorf("update deployment %s/%s: %w", f.namespace, deploymentName, err)
			}
			fmt.Printf("Triggered rollout for Deployment %s/%s.\n", f.namespace, deploymentName)
			return nil
		},
	}
	addKubeFlags(cmd, &f)
	cmd.Flags().StringVar(&deploymentName, "deployment-name", "capali-controller-manager",
		"CAPALI controller Deployment name (kustomize namePrefix + controller-manager)")
	return cmd
}
