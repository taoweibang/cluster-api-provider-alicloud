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
	"regexp"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation/field"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	ackv1beta2 "sigs.k8s.io/cluster-api-provider-alicloud/v2/controlplane/ack/api/v1beta2"
)

// versionPattern matches ACK Kubernetes version strings like "1.28.9-aliyun.1" or "1.30".
var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9]+)?(-[a-zA-Z0-9.]+)?$`)

// AliCloudManagedControlPlaneWebhook implements validation and defaulting webhooks for AliCloudManagedControlPlane.
type AliCloudManagedControlPlaneWebhook struct{}

var _ webhook.CustomDefaulter = &AliCloudManagedControlPlaneWebhook{}
var _ webhook.CustomValidator = &AliCloudManagedControlPlaneWebhook{}

// SetupWebhookWithManager registers the webhook with the manager.
func (w *AliCloudManagedControlPlaneWebhook) SetupWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(&ackv1beta2.AliCloudManagedControlPlane{}).
		WithDefaulter(w).
		WithValidator(w).
		Complete()
}

// Default applies default values to AliCloudManagedControlPlane.
func (w *AliCloudManagedControlPlaneWebhook) Default(_ context.Context, obj runtime.Object) error {
	mcp, ok := obj.(*ackv1beta2.AliCloudManagedControlPlane)
	if !ok {
		return fmt.Errorf("expected AliCloudManagedControlPlane but got %T", obj)
	}
	mcp.Default()
	return nil
}

// ValidateCreate validates a new AliCloudManagedControlPlane.
func (w *AliCloudManagedControlPlaneWebhook) ValidateCreate(_ context.Context, obj runtime.Object) (admission.Warnings, error) {
	mcp, ok := obj.(*ackv1beta2.AliCloudManagedControlPlane)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudManagedControlPlane but got %T", obj)
	}

	return nil, w.validate(nil, mcp)
}

// ValidateUpdate validates an update to an AliCloudManagedControlPlane.
func (w *AliCloudManagedControlPlaneWebhook) ValidateUpdate(_ context.Context, oldObj, newObj runtime.Object) (admission.Warnings, error) {
	oldMCP, ok := oldObj.(*ackv1beta2.AliCloudManagedControlPlane)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudManagedControlPlane but got %T", oldObj)
	}
	newMCP, ok := newObj.(*ackv1beta2.AliCloudManagedControlPlane)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudManagedControlPlane but got %T", newObj)
	}

	return nil, w.validate(oldMCP, newMCP)
}

// ValidateDelete validates deletion of an AliCloudManagedControlPlane.
func (w *AliCloudManagedControlPlaneWebhook) ValidateDelete(_ context.Context, _ runtime.Object) (admission.Warnings, error) {
	return nil, nil
}

func (w *AliCloudManagedControlPlaneWebhook) validate(old, mcp *ackv1beta2.AliCloudManagedControlPlane) error {
	var allErrs field.ErrorList

	// Region is required.
	if mcp.Spec.Region == "" {
		allErrs = append(allErrs,
			field.Required(field.NewPath("spec", "region"), "region is required"))
	}

	// Validate Kubernetes version format if provided.
	if mcp.Spec.Version != nil && *mcp.Spec.Version != "" {
		if !versionPattern.MatchString(*mcp.Spec.Version) {
			allErrs = append(allErrs,
				field.Invalid(field.NewPath("spec", "version"), *mcp.Spec.Version,
					"version must match pattern like '1.28.9-aliyun.1' or '1.30'"))
		}
	}

	// Validate endpoint access: both cannot be false simultaneously.
	pub := mcp.Spec.EndpointAccess.Public
	priv := mcp.Spec.EndpointAccess.Private
	if pub != nil && !*pub && priv != nil && !*priv {
		allErrs = append(allErrs,
			field.Invalid(field.NewPath("spec", "endpointAccess"), mcp.Spec.EndpointAccess,
				"at least one of public or private endpoint access must be enabled"))
	}

	// Immutability checks (only on updates).
	if old != nil {
		if old.Spec.Region != mcp.Spec.Region {
			allErrs = append(allErrs,
				field.Forbidden(field.NewPath("spec", "region"), "region is immutable"))
		}

		if old.Spec.ClusterType != mcp.Spec.ClusterType {
			allErrs = append(allErrs,
				field.Forbidden(field.NewPath("spec", "clusterType"), "clusterType is immutable"))
		}

		if old.Spec.ACKClusterID != "" && old.Spec.ACKClusterID != mcp.Spec.ACKClusterID {
			allErrs = append(allErrs,
				field.Forbidden(field.NewPath("spec", "ackClusterID"), "ackClusterID is immutable once set"))
		}
	}

	if len(allErrs) > 0 {
		return apierrors.NewInvalid(
			ackv1beta2.GroupVersion.WithKind(ackv1beta2.AliCloudManagedControlPlaneKind).GroupKind(),
			mcp.Name,
			allErrs)
	}

	return nil
}
