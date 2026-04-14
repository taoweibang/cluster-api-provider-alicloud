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
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation/field"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

// AliCloudClusterWebhook implements validation and defaulting webhooks for AliCloudCluster.
type AliCloudClusterWebhook struct{}

var _ webhook.CustomDefaulter = &AliCloudClusterWebhook{}
var _ webhook.CustomValidator = &AliCloudClusterWebhook{}

func (w *AliCloudClusterWebhook) SetupWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(&infrav1.AliCloudCluster{}).
		WithDefaulter(w).
		WithValidator(w).
		Complete()
}

func (w *AliCloudClusterWebhook) Default(_ context.Context, obj runtime.Object) error {
	c, ok := obj.(*infrav1.AliCloudCluster)
	if !ok {
		return fmt.Errorf("expected AliCloudCluster but got %T", obj)
	}
	c.Default()
	return nil
}

func (w *AliCloudClusterWebhook) ValidateCreate(_ context.Context, obj runtime.Object) (admission.Warnings, error) {
	c, ok := obj.(*infrav1.AliCloudCluster)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudCluster but got %T", obj)
	}

	var allErrs field.ErrorList

	if c.Spec.Region == "" {
		allErrs = append(allErrs, field.Required(field.NewPath("spec", "region"), "region is required"))
	}

	if err := c.Spec.AdditionalTags.Validate(); err != nil {
		allErrs = append(allErrs, field.Invalid(field.NewPath("spec", "additionalTags"), c.Spec.AdditionalTags, err.Error()))
	}

	if c.Spec.Bastion.Enabled {
		if err := c.Spec.Bastion.Validate(); err != nil {
			allErrs = append(allErrs, field.Invalid(field.NewPath("spec", "bastion"), c.Spec.Bastion, err.Error()))
		}
	}

	if len(allErrs) > 0 {
		return nil, apierrors.NewInvalid(infrav1.GroupVersion.WithKind("AliCloudCluster").GroupKind(), c.Name, allErrs)
	}

	return nil, nil
}

func (w *AliCloudClusterWebhook) ValidateUpdate(_ context.Context, oldObj, newObj runtime.Object) (admission.Warnings, error) {
	oldC, ok := oldObj.(*infrav1.AliCloudCluster)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudCluster but got %T", oldObj)
	}
	newC, ok := newObj.(*infrav1.AliCloudCluster)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudCluster but got %T", newObj)
	}

	var allErrs field.ErrorList

	if oldC.Spec.Region != newC.Spec.Region {
		allErrs = append(allErrs, field.Forbidden(field.NewPath("spec", "region"), "region is immutable"))
	}

	if oldC.Spec.NetworkSpec.VPC.ID != "" && oldC.Spec.NetworkSpec.VPC.ID != newC.Spec.NetworkSpec.VPC.ID {
		allErrs = append(allErrs, field.Forbidden(field.NewPath("spec", "network", "vpc", "id"), "VPC ID is immutable once set"))
	}

	if err := newC.Spec.AdditionalTags.Validate(); err != nil {
		allErrs = append(allErrs, field.Invalid(field.NewPath("spec", "additionalTags"), newC.Spec.AdditionalTags, err.Error()))
	}

	if oldC.Spec.IdentityRef != nil && newC.Spec.IdentityRef == nil {
		allErrs = append(allErrs, field.Invalid(field.NewPath("spec", "identityRef"), newC.Spec.IdentityRef, "field cannot be set to nil"))
	}

	if len(allErrs) > 0 {
		return nil, apierrors.NewInvalid(infrav1.GroupVersion.WithKind("AliCloudCluster").GroupKind(), newC.Name, allErrs)
	}

	return nil, nil
}

func (w *AliCloudClusterWebhook) ValidateDelete(_ context.Context, _ runtime.Object) (admission.Warnings, error) {
	return nil, nil
}
