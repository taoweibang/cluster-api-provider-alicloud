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

// AliCloudMachineWebhook implements validation and defaulting webhooks for AliCloudMachine.
type AliCloudMachineWebhook struct{}

var _ webhook.CustomDefaulter = &AliCloudMachineWebhook{}
var _ webhook.CustomValidator = &AliCloudMachineWebhook{}

func (w *AliCloudMachineWebhook) SetupWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(&infrav1.AliCloudMachine{}).
		WithDefaulter(w).
		WithValidator(w).
		Complete()
}

func (w *AliCloudMachineWebhook) Default(_ context.Context, _ runtime.Object) error {
	return nil
}

func (w *AliCloudMachineWebhook) ValidateCreate(_ context.Context, obj runtime.Object) (admission.Warnings, error) {
	m, ok := obj.(*infrav1.AliCloudMachine)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudMachine but got %T", obj)
	}

	if m.Spec.InstanceType == "" {
		return nil, fmt.Errorf("instanceType is required")
	}

	return nil, nil
}

func (w *AliCloudMachineWebhook) ValidateUpdate(_ context.Context, oldObj, newObj runtime.Object) (admission.Warnings, error) {
	oldM, ok := oldObj.(*infrav1.AliCloudMachine)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudMachine but got %T", oldObj)
	}
	newM, ok := newObj.(*infrav1.AliCloudMachine)
	if !ok {
		return nil, fmt.Errorf("expected AliCloudMachine but got %T", newObj)
	}

	if oldM.Spec.InstanceType != newM.Spec.InstanceType {
		return nil, fmt.Errorf("instanceType is immutable")
	}

	return nil, nil
}

func (w *AliCloudMachineWebhook) ValidateDelete(_ context.Context, _ runtime.Object) (admission.Warnings, error) {
	return nil, nil
}
