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

package ack

import (
	"context"
	"fmt"

	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"

	ackv1beta2 "sigs.k8s.io/cluster-api-provider-alicloud/v2/controlplane/ack/api/v1beta2"
)

// ReconcileKubeconfig fetches the kubeconfig from ACK and writes it as a CAPI-standard
// Secret (<cluster>-kubeconfig) in the cluster namespace.
func (s *Service) ReconcileKubeconfig(ctx context.Context, k8sClient client.Client) error {
	clusterID := s.scope.ACKClusterID()
	if clusterID == "" {
		return errors.New("ACK cluster ID not set; cannot fetch kubeconfig")
	}

	clusterName := s.scope.Name()
	namespace := s.scope.Namespace()
	secretName := fmt.Sprintf("%s-kubeconfig", clusterName)
	secretKey := types.NamespacedName{Name: secretName, Namespace: namespace}

	// Check if the secret already exists.
	existing := &corev1.Secret{}
	if err := k8sClient.Get(ctx, secretKey, existing); err != nil && !apierrors.IsNotFound(err) {
		return errors.Wrap(err, "getting kubeconfig secret")
	}

	// Fetch kubeconfig from ACK.
	// Use internal IP endpoint when private-only access is configured.
	privateIP := false
	mcp := s.scope.AliCloudManagedControlPlane
	if mcp.Spec.EndpointAccess.Public != nil && !*mcp.Spec.EndpointAccess.Public {
		privateIP = true
	}

	kubeconfig, err := s.GetKubeconfig(clusterID, privateIP)
	if err != nil {
		v1beta1conditions.MarkFalse(mcp,
			ackv1beta2.KubeconfigAvailableCondition,
			ackv1beta2.KubeconfigUnavailableReason,
			clusterv1beta1.ConditionSeverityWarning, "failed to fetch kubeconfig: %v", err)
		return errors.Wrap(err, "fetching ACK kubeconfig")
	}

	// Build the secret following CAPI standard.
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      secretName,
			Namespace: namespace,
			Labels: map[string]string{
				"cluster.x-k8s.io/cluster-name": clusterName,
			},
			OwnerReferences: []metav1.OwnerReference{
				{
					APIVersion: ackv1beta2.GroupVersion.String(),
					Kind:       ackv1beta2.AliCloudManagedControlPlaneKind,
					Name:       mcp.Name,
					UID:        mcp.UID,
				},
			},
		},
		Data: map[string][]byte{
			"value": []byte(kubeconfig),
		},
		Type: corev1.SecretTypeOpaque,
	}

	if apierrors.IsNotFound(k8sClient.Get(ctx, secretKey, &corev1.Secret{})) {
		if err := k8sClient.Create(ctx, secret); err != nil {
			return errors.Wrap(err, "creating kubeconfig secret")
		}
		s.scope.Info("Created ACK kubeconfig secret", "secret", secretName)
	} else {
		existing.Data = secret.Data
		if err := k8sClient.Update(ctx, existing); err != nil {
			return errors.Wrap(err, "updating kubeconfig secret")
		}
		s.scope.Info("Updated ACK kubeconfig secret", "secret", secretName)
	}

	v1beta1conditions.MarkTrue(mcp, ackv1beta2.KubeconfigAvailableCondition)
	return nil
}
