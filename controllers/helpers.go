/*
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for specific language governing permissions and
limitations under the License.
*/

package controllers

import (
	"encoding/json"
	"fmt"

	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/types"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services"
)

const (
	// TagsLastAppliedAnnotation is the annotation key for last-applied tags.
	TagsLastAppliedAnnotation = "sigs.k8s.io/cluster-api-provider-alicloud-last-applied-tags"

	// VolumeTagsLastAppliedAnnotation is the annotation key for last-applied volume tags.
	VolumeTagsLastAppliedAnnotation = "sigs.k8s.io/cluster-api-provider-alicloud-last-applied-volume-tags"
)

// ValidateNamesAndDisable validates that all provided controller names are known
// and returns a set of disabled controllers. Unknown names cause an error.
func ValidateNamesAndDisable(allControllers []string, disabledControllers []string) (map[string]bool, error) {
	known := make(map[string]bool, len(allControllers))
	for _, c := range allControllers {
		known[c] = true
	}

	disabled := make(map[string]bool, len(disabledControllers))
	for _, c := range disabledControllers {
		if !known[c] {
			return nil, fmt.Errorf("unknown controller name %q in disabled list, known controllers: %v", c, allControllers)
		}
		disabled[c] = true
	}

	return disabled, nil
}

//nolint:unused // Stubs retained for parity with CAPA machine reconciler helpers; wiring may follow later.
func (r *AliCloudMachineReconciler) getECSService(scope interface{ AliCloudMachineECSScope() }) services.ECSInterface {
	return nil
}

//nolint:unused // Stubs retained for parity with CAPA machine reconciler helpers; wiring may follow later.
func (r *AliCloudMachineReconciler) getSLBService(scope interface{ AliCloudMachineSLBScope() }) services.SLBInterface {
	return nil
}

//nolint:unused // Used when tag reconciliation is wired into the machine reconciler.
func (r *AliCloudMachineReconciler) ensureTags(machineScope tagScope, additionalTags map[string]string) (bool, error) {
	annotation, err := r.machineAnnotationJSON(machineScope.GetAliCloudMachine(), TagsLastAppliedAnnotation)
	if err != nil {
		return false, err
	}

	changed := tagsChanged(annotation, additionalTags)
	if !changed {
		return false, nil
	}

	if err := r.updateMachineAnnotationJSON(machineScope.GetAliCloudMachine(), TagsLastAppliedAnnotation, additionalTags); err != nil {
		return false, err
	}

	return true, nil
}

//nolint:unused // Used by ensureTags when that path is enabled.
type tagScope interface {
	GetAliCloudMachine() *infrav1.AliCloudMachine
}

func tagsChanged(existing map[string]interface{}, desired map[string]string) bool {
	if len(existing) != len(desired) {
		return true
	}
	for k, v := range desired {
		if ev, ok := existing[k]; !ok || ev != v {
			return true
		}
	}
	return false
}

//nolint:unused // Used by ensureTags when that path is enabled.
func (r *AliCloudMachineReconciler) machineAnnotationJSON(machine *infrav1.AliCloudMachine, annotation string) (map[string]interface{}, error) {
	out := map[string]interface{}{}
	if machine.Annotations == nil {
		return out, nil
	}
	jsonAnnotation := machine.Annotations[annotation]
	if jsonAnnotation == "" {
		return out, nil
	}
	if err := json.Unmarshal([]byte(jsonAnnotation), &out); err != nil {
		return out, err
	}
	return out, nil
}

//nolint:unused // Used by ensureTags when that path is enabled.
func (r *AliCloudMachineReconciler) updateMachineAnnotationJSON(machine *infrav1.AliCloudMachine, annotation string, content interface{}) error {
	b, err := json.Marshal(content)
	if err != nil {
		return errors.Wrapf(err, "failed to marshal annotation %q", annotation)
	}
	if machine.Annotations == nil {
		machine.Annotations = map[string]string{}
	}
	machine.Annotations[annotation] = string(b)
	return nil
}

// patchKey returns the NamespacedName key from namespace and name.
func patchKey(namespace, name string) types.NamespacedName {
	return types.NamespacedName{
		Namespace: namespace,
		Name:      name,
	}
}
