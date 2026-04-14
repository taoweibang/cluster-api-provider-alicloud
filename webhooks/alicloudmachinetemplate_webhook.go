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

	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

// AliCloudMachineTemplateWebhook implements webhooks for AliCloudMachineTemplate.
type AliCloudMachineTemplateWebhook struct{}

var _ webhook.CustomDefaulter = &AliCloudMachineTemplateWebhook{}
var _ webhook.CustomValidator = &AliCloudMachineTemplateWebhook{}

func (w *AliCloudMachineTemplateWebhook) SetupWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(&infrav1.AliCloudMachineTemplate{}).
		WithDefaulter(w).
		WithValidator(w).
		Complete()
}

func (w *AliCloudMachineTemplateWebhook) Default(_ context.Context, _ runtime.Object) error {
	return nil
}

func (w *AliCloudMachineTemplateWebhook) ValidateCreate(_ context.Context, obj runtime.Object) (admission.Warnings, error) {
	t, ok := obj.(*infrav1.AliCloudMachineTemplate)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudMachineTemplate but got %T", obj)
	}

	if t.Spec.Template.Spec.InstanceType == "" {
		return nil, fmt.Errorf("instanceType is required")
	}

	return nil, nil
}

func (w *AliCloudMachineTemplateWebhook) ValidateUpdate(_ context.Context, _, _ runtime.Object) (admission.Warnings, error) {
	return nil, nil
}

func (w *AliCloudMachineTemplateWebhook) ValidateDelete(_ context.Context, _ runtime.Object) (admission.Warnings, error) {
	return nil, nil
}
