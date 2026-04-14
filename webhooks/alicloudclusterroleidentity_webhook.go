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

package webhooks

import (
	"context"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation/field"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

// AliCloudClusterRoleIdentityWebhook implements webhooks for AliCloudClusterRoleIdentity.
type AliCloudClusterRoleIdentityWebhook struct{}

var (
	_ webhook.CustomValidator = &AliCloudClusterRoleIdentityWebhook{}
	_ webhook.CustomDefaulter = &AliCloudClusterRoleIdentityWebhook{}
)

func (w *AliCloudClusterRoleIdentityWebhook) SetupWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(&infrav1.AliCloudClusterRoleIdentity{}).
		WithValidator(w).
		WithDefaulter(w).
		Complete()
}

func (w *AliCloudClusterRoleIdentityWebhook) ValidateCreate(_ context.Context, obj runtime.Object) (admission.Warnings, error) {
	r, ok := obj.(*infrav1.AliCloudClusterRoleIdentity)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudClusterRoleIdentity but got %T", obj)
	}

	if r.Spec.SourceIdentityRef == nil {
		return nil, field.Invalid(field.NewPath("spec", "sourceIdentityRef"), r.Spec.SourceIdentityRef, "sourceIdentityRef is required")
	}

	if r.Spec.RoleARN == "" {
		return nil, field.Invalid(field.NewPath("spec", "roleARN"), r.Spec.RoleARN, "roleARN is required")
	}

	if r.Spec.AllowedNamespaces != nil {
		if _, err := metav1.LabelSelectorAsSelector(&r.Spec.AllowedNamespaces.Selector); err != nil {
			return nil, field.Invalid(field.NewPath("spec", "allowedNamespaces", "selector"), r.Spec.AllowedNamespaces.Selector, err.Error())
		}
	}

	return nil, nil
}

func (w *AliCloudClusterRoleIdentityWebhook) ValidateUpdate(_ context.Context, oldObj, newObj runtime.Object) (admission.Warnings, error) {
	newR, ok := newObj.(*infrav1.AliCloudClusterRoleIdentity)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudClusterRoleIdentity but got %T", newObj)
	}

	oldR, ok := oldObj.(*infrav1.AliCloudClusterRoleIdentity)
	if !ok {
		return nil, apierrors.NewBadRequest(fmt.Sprintf("expected AliCloudClusterRoleIdentity but got %T", oldObj))
	}

	if oldR.Spec.SourceIdentityRef != nil && newR.Spec.SourceIdentityRef == nil {
		return nil, field.Invalid(field.NewPath("spec", "sourceIdentityRef"), newR.Spec.SourceIdentityRef, "field cannot be set to nil")
	}

	if newR.Spec.AllowedNamespaces != nil {
		if _, err := metav1.LabelSelectorAsSelector(&newR.Spec.AllowedNamespaces.Selector); err != nil {
			return nil, field.Invalid(field.NewPath("spec", "allowedNamespaces", "selector"), newR.Spec.AllowedNamespaces.Selector, err.Error())
		}
	}

	return nil, nil
}

func (w *AliCloudClusterRoleIdentityWebhook) ValidateDelete(_ context.Context, _ runtime.Object) (admission.Warnings, error) {
	return nil, nil
}

func (w *AliCloudClusterRoleIdentityWebhook) Default(_ context.Context, _ runtime.Object) error {
	return nil
}
