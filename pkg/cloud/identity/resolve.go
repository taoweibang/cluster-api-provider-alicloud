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

package identity

import (
	"context"
	"fmt"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/google/go-cmp/cmp"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	"sigs.k8s.io/cluster-api/util"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"
	v1beta1patch "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/patch"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/util/system"
)

const (
	notPermittedError = "Namespace is not permitted to use %s: %s"
)

// ResolveOpenAPIConfig resolves AliCloud OpenAPI credentials from AliCloudCluster identityRef
// and updates conditions on the infra cluster (AliCloudCluster), mirroring CAPA semantics.
func ResolveOpenAPIConfig(ctx context.Context, k8sClient client.Client, clusterScoper cloud.SessionMetadata, region string) (*openapi.Config, error) {
	ref := clusterScoper.IdentityRef()
	if ref == nil {
		ref = &infrav1.AliCloudIdentityReference{
			Kind: infrav1.ControllerIdentityKind,
			Name: infrav1.AliCloudClusterControllerIdentityName,
		}
	}

	cfg, err := resolveConfigForRef(ctx, k8sClient, clusterScoper, ref, region)
	if err != nil {
		v1beta1conditions.MarkFalse(clusterScoper.InfraCluster(), infrav1.PrincipalCredentialRetrievedCondition,
			infrav1.PrincipalCredentialRetrievalFailedReason, clusterv1beta1.ConditionSeverityError, "%s", err.Error())
		return nil, err
	}
	if cfg == nil {
		err := errors.New("resolved config is nil")
		v1beta1conditions.MarkFalse(clusterScoper.InfraCluster(), infrav1.PrincipalCredentialRetrievedCondition,
			infrav1.PrincipalCredentialRetrievalFailedReason, clusterv1beta1.ConditionSeverityError, "%s", err.Error())
		return nil, err
	}

	v1beta1conditions.MarkTrue(clusterScoper.InfraCluster(), infrav1.PrincipalCredentialRetrievedCondition)
	return cfg, nil
}

func resolveConfigForRef(ctx context.Context, k8sClient client.Client, clusterScoper cloud.SessionMetadata, ref *infrav1.AliCloudIdentityReference, region string) (*openapi.Config, error) {
	if ref == nil {
		return nil, errors.New("identity reference is nil")
	}

	identityObjectKey := client.ObjectKey{Name: ref.Name}

	switch ref.Kind {
	case infrav1.ControllerIdentityKind:
		controllerIdentity, err := ensureControllerIdentity(ctx, k8sClient, clusterScoper, identityObjectKey)
		if err != nil {
			return nil, err
		}
		return NewOpenAPIConfigFromEnvWithECSMetadata(region, controllerIdentity.Spec.ECSMetadataRoleName)

	case infrav1.ClusterStaticIdentityKind:
		return buildStaticIdentityConfig(ctx, k8sClient, clusterScoper, identityObjectKey, region)

	case infrav1.ClusterRoleIdentityKind:
		roleIdentity := &infrav1.AliCloudClusterRoleIdentity{}
		if err := k8sClient.Get(ctx, identityObjectKey, roleIdentity); err != nil {
			return nil, err
		}
		canUse, err := isClusterPermittedToUsePrincipal(k8sClient, roleIdentity.Spec.AllowedNamespaces, clusterScoper.Namespace())
		if err != nil {
			return nil, err
		}
		if !canUse {
			setPrincipalUsageNotAllowed(ref.Kind, identityObjectKey, clusterScoper)
			return nil, errors.Errorf(notPermittedError, ref.Kind, roleIdentity.Name)
		}
		v1beta1conditions.MarkTrue(clusterScoper.InfraCluster(), infrav1.PrincipalUsageAllowedCondition)

		if roleIdentity.Spec.SourceIdentityRef == nil {
			return nil, errors.New("sourceIdentityRef is required for AliCloudClusterRoleIdentity")
		}
		sourceCfg, err := resolveConfigForRef(ctx, k8sClient, clusterScoper, roleIdentity.Spec.SourceIdentityRef, region)
		if err != nil {
			return nil, err
		}
		return assumeRAMRole(sourceCfg, region, roleIdentity)

	default:
		return nil, errors.Errorf("unknown identity kind %q", ref.Kind)
	}
}

func ensureControllerIdentity(ctx context.Context, k8sClient client.Client, clusterScoper cloud.SessionMetadata, identityObjectKey client.ObjectKey) (*infrav1.AliCloudClusterControllerIdentity, error) {
	if identityObjectKey.Name != infrav1.AliCloudClusterControllerIdentityName {
		return nil, errors.Errorf("expected AliCloudClusterControllerIdentity name %q, got %q",
			infrav1.AliCloudClusterControllerIdentityName, identityObjectKey.Name)
	}
	controllerIdentity := &infrav1.AliCloudClusterControllerIdentity{}
	if err := k8sClient.Get(ctx, identityObjectKey, controllerIdentity); err != nil {
		return nil, err
	}
	canUse, err := isClusterPermittedToUsePrincipal(k8sClient, controllerIdentity.Spec.AllowedNamespaces, clusterScoper.Namespace())
	if err != nil {
		return nil, err
	}
	if !canUse {
		setPrincipalUsageNotAllowed(infrav1.ControllerIdentityKind, identityObjectKey, clusterScoper)
		return nil, errors.Errorf(notPermittedError, infrav1.ControllerIdentityKind, controllerIdentity.Name)
	}
	v1beta1conditions.MarkTrue(clusterScoper.InfraCluster(), infrav1.PrincipalUsageAllowedCondition)
	return controllerIdentity, nil
}

func buildStaticIdentityConfig(ctx context.Context, k8sClient client.Client, clusterScoper cloud.SessionMetadata, identityObjectKey client.ObjectKey, region string) (*openapi.Config, error) {
	staticPrincipal := &infrav1.AliCloudClusterStaticIdentity{}
	if err := k8sClient.Get(ctx, identityObjectKey, staticPrincipal); err != nil {
		return nil, err
	}
	secret := &corev1.Secret{}
	secretKey := client.ObjectKey{Name: staticPrincipal.Spec.SecretRef, Namespace: system.GetManagerNamespace()}
	if err := k8sClient.Get(ctx, secretKey, secret); err != nil {
		return nil, err
	}

	patchHelper, err := v1beta1patch.NewHelper(secret, k8sClient)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to init patch helper for secret %s/%s", secret.Namespace, secret.Name)
	}
	secret.OwnerReferences = util.EnsureOwnerRef(secret.OwnerReferences, metav1.OwnerReference{
		APIVersion: infrav1.GroupVersion.String(),
		Kind:       string(infrav1.ClusterStaticIdentityKind),
		Name:       staticPrincipal.Name,
		UID:        staticPrincipal.UID,
	})
	if err := patchHelper.Patch(ctx, secret); err != nil {
		return nil, errors.Wrapf(err, "failed to patch secret %s/%s", secret.Namespace, secret.Name)
	}

	canUse, err := isClusterPermittedToUsePrincipal(k8sClient, staticPrincipal.Spec.AllowedNamespaces, clusterScoper.Namespace())
	if err != nil {
		return nil, err
	}
	if !canUse {
		setPrincipalUsageNotAllowed(infrav1.ClusterStaticIdentityKind, identityObjectKey, clusterScoper)
		return nil, errors.Errorf(notPermittedError, infrav1.ClusterStaticIdentityKind, staticPrincipal.Name)
	}
	v1beta1conditions.MarkTrue(clusterScoper.InfraCluster(), infrav1.PrincipalUsageAllowedCondition)

	ak, sk, token, err := staticKeysFromSecret(secret.Data)
	if err != nil {
		return nil, err
	}
	return newOpenAPIConfig(region, ak, sk, token)
}

func setPrincipalUsageNotAllowed(kind infrav1.AliCloudIdentityKind, identityObjectKey client.ObjectKey, clusterScoper cloud.SessionMetadata) {
	errMsg := fmt.Sprintf(notPermittedError, kind, identityObjectKey.Name)
	if clusterScoper.IdentityRef() != nil && clusterScoper.IdentityRef().Name == identityObjectKey.Name {
		v1beta1conditions.MarkFalse(clusterScoper.InfraCluster(), infrav1.PrincipalUsageAllowedCondition,
			infrav1.PrincipalUsageUnauthorizedReason, clusterv1beta1.ConditionSeverityError, "%s", errMsg)
	} else {
		v1beta1conditions.MarkFalse(clusterScoper.InfraCluster(), infrav1.PrincipalUsageAllowedCondition,
			infrav1.SourcePrincipalUsageUnauthorizedReason, clusterv1beta1.ConditionSeverityError, "%s", errMsg)
	}
}

// isClusterPermittedToUsePrincipal matches CAPA: nil allowedNamespaces denies; empty struct allows all.
func isClusterPermittedToUsePrincipal(k8sClient client.Client, allowedNs *infrav1.AllowedNamespaces, clusterNamespace string) (bool, error) {
	if allowedNs == nil {
		return false, nil
	}
	if cmp.Equal(*allowedNs, infrav1.AllowedNamespaces{}) {
		return true, nil
	}
	for _, v := range allowedNs.NamespaceList {
		if v == clusterNamespace {
			return true, nil
		}
	}
	selector, err := metav1.LabelSelectorAsSelector(&allowedNs.Selector)
	if err != nil {
		return false, errors.Wrap(err, "failed to parse allowedNamespaces selector")
	}
	if selector.Empty() {
		return false, nil
	}
	namespaces := &corev1.NamespaceList{}
	if err := k8sClient.List(context.Background(), namespaces, client.MatchingLabelsSelector{Selector: selector}); err != nil {
		return false, errors.Wrap(err, "failed to list namespaces for identity allowedNamespaces")
	}
	for i := range namespaces.Items {
		if namespaces.Items[i].Name == clusterNamespace {
			return true, nil
		}
	}
	return false, nil
}

func staticKeysFromSecret(data map[string][]byte) (accessKeyID, accessKeySecret, securityToken string, err error) {
	try := func(keys ...string) (string, bool) {
		for _, k := range keys {
			if v, ok := data[k]; ok && len(v) > 0 {
				return string(v), true
			}
		}
		return "", false
	}
	ak, ok1 := try("AccessKeyID", "accessKeyId", "ALIBABA_CLOUD_ACCESS_KEY_ID")
	sk, ok2 := try("SecretAccessKey", "accessKeySecret", "ALIBABA_CLOUD_ACCESS_KEY_SECRET")
	if !ok1 || !ok2 {
		return "", "", "", errors.New("secret must contain AccessKeyID/accessKeyId and SecretAccessKey/accessKeySecret")
	}
	token, _ := try("SessionToken", "securityToken", "ALIBABA_CLOUD_SECURITY_TOKEN")
	return ak, sk, token, nil
}
