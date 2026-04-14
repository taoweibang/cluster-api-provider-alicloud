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
	"testing"

	"github.com/onsi/gomega"
)

// TestACKClusterStateConstants verifies the state constants are correctly defined.
func TestACKClusterStateConstants(t *testing.T) {
	g := gomega.NewWithT(t)

	g.Expect(ACKClusterStateRunning).To(gomega.Equal("running"))
	g.Expect(ACKClusterStateFailed).To(gomega.Equal("failed"))
	g.Expect(ACKClusterStateDeleting).To(gomega.Equal("deleting"))
	g.Expect(ACKClusterStateDeleted).To(gomega.Equal("deleted"))
}

// TestUpdateStatusFromClusterDetail_NilBody verifies that nil body is handled gracefully.
func TestUpdateStatusFromClusterDetail_NilBody(t *testing.T) {
	g := gomega.NewWithT(t)

	svc := &Service{}
	// Should not panic
	g.Expect(func() {
		svc.updateStatusFromClusterDetail(nil)
	}).ToNot(gomega.Panic())
}
