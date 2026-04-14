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

	expinfrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/exp/api/v1beta2"
)

// AliCloudManagedMachinePoolWebhook implements validation and defaulting webhooks for AliCloudManagedMachinePool.
type AliCloudManagedMachinePoolWebhook struct{}

var _ webhook.CustomDefaulter = &AliCloudManagedMachinePoolWebhook{}
var _ webhook.CustomValidator = &AliCloudManagedMachinePoolWebhook{}

// SetupWebhookWithManager registers the webhook with the manager.
func (w *AliCloudManagedMachinePoolWebhook) SetupWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(&expinfrav1.AliCloudManagedMachinePool{}).
		WithDefaulter(w).
		WithValidator(w).
		Complete()
}

// Default applies default values to AliCloudManagedMachinePool.
func (w *AliCloudManagedMachinePoolWebhook) Default(_ context.Context, obj runtime.Object) error {
	pool, ok := obj.(*expinfrav1.AliCloudManagedMachinePool)
	if !ok {
		return fmt.Errorf("expected AliCloudManagedMachinePool but got %T", obj)
	}

	if pool.Spec.ImageType == "" {
		pool.Spec.ImageType = expinfrav1.AliyunLinux3ImageType
	}
	if pool.Spec.InstanceChargeType == "" {
		pool.Spec.InstanceChargeType = expinfrav1.PostPaidChargeType
	}

	return nil
}

// ValidateCreate validates a new AliCloudManagedMachinePool.
func (w *AliCloudManagedMachinePoolWebhook) ValidateCreate(_ context.Context, obj runtime.Object) (admission.Warnings, error) {
	pool, ok := obj.(*expinfrav1.AliCloudManagedMachinePool)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudManagedMachinePool but got %T", obj)
	}

	return nil, w.validate(nil, pool)
}

// ValidateUpdate validates an update to an AliCloudManagedMachinePool.
func (w *AliCloudManagedMachinePoolWebhook) ValidateUpdate(_ context.Context, oldObj, newObj runtime.Object) (admission.Warnings, error) {
	oldPool, ok := oldObj.(*expinfrav1.AliCloudManagedMachinePool)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudManagedMachinePool but got %T", oldObj)
	}
	newPool, ok := newObj.(*expinfrav1.AliCloudManagedMachinePool)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudManagedMachinePool but got %T", newObj)
	}

	return nil, w.validate(oldPool, newPool)
}

// ValidateDelete validates deletion of an AliCloudManagedMachinePool.
func (w *AliCloudManagedMachinePoolWebhook) ValidateDelete(_ context.Context, _ runtime.Object) (admission.Warnings, error) {
	return nil, nil
}

func (w *AliCloudManagedMachinePoolWebhook) validate(old, pool *expinfrav1.AliCloudManagedMachinePool) error {
	var allErrs field.ErrorList

	// InstanceTypes is required.
	if len(pool.Spec.InstanceTypes) == 0 {
		allErrs = append(allErrs,
			field.Required(field.NewPath("spec", "instanceTypes"), "at least one instance type is required"))
	}

	// Scaling configuration validation.
	if pool.Spec.Scaling != nil {
		scaling := pool.Spec.Scaling
		if scaling.MinSize != nil && scaling.MaxSize != nil && *scaling.MinSize > *scaling.MaxSize {
			allErrs = append(allErrs,
				field.Invalid(field.NewPath("spec", "scaling", "minSize"), *scaling.MinSize,
					"minSize must be less than or equal to maxSize"))
		}
	}

	// Immutability checks (only on updates).
	if old != nil && old.Spec.NodePoolName != "" && old.Spec.NodePoolName != pool.Spec.NodePoolName {
		allErrs = append(allErrs,
			field.Forbidden(field.NewPath("spec", "nodePoolName"), "nodePoolName is immutable once set"))
	}

	if len(allErrs) > 0 {
		return apierrors.NewInvalid(
			expinfrav1.GroupVersion.WithKind("AliCloudManagedMachinePool").GroupKind(),
			pool.Name,
			allErrs)
	}

	return nil
}
