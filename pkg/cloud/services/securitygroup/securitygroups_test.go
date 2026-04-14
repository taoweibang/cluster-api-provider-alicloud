package securitygroup

import (
	"fmt"
	"testing"

	"github.com/alibabacloud-go/tea/tea"
	. "github.com/onsi/gomega"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

func TestSecurityGroupIsNotFound(t *testing.T) {
	g := NewWithT(t)

	g.Expect(IsNotFound(newSDKError("InvalidSecurityGroupId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsNotFound(newSDKError("InvalidVpcId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsNotFound(newSDKError("Throttling", "throttled"))).To(BeFalse())
	g.Expect(IsNotFound(fmt.Errorf("random error"))).To(BeFalse())
}

func TestSecurityGroupIsTerminal(t *testing.T) {
	g := NewWithT(t)

	g.Expect(IsTerminal(newSDKError("InvalidSecurityGroupId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsTerminal(newSDKError("InvalidParameter", "bad param"))).To(BeTrue())
	g.Expect(IsTerminal(newSDKError("InvalidParameterValue", "bad param value"))).To(BeTrue())
	g.Expect(IsTerminal(newSDKError("Throttling", "throttled"))).To(BeFalse())
}

func TestSecurityGroupIsRetryable(t *testing.T) {
	g := NewWithT(t)

	g.Expect(IsRetryable(newSDKError("Throttling", "throttled"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("ServiceUnavailable", "unavailable"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("InternalError", "internal"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("OperationConflict", "conflict"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("InvalidSecurityGroupId.NotFound", "not found"))).To(BeFalse())
}

func TestRequiredRoles(t *testing.T) {
	g := NewWithT(t)

	g.Expect(requiredRoles).To(ContainElement(infrav1.SecurityGroupAPIServerLB))
	g.Expect(requiredRoles).To(ContainElement(infrav1.SecurityGroupLB))
	g.Expect(requiredRoles).To(ContainElement(infrav1.SecurityGroupControlPlane))
	g.Expect(requiredRoles).To(ContainElement(infrav1.SecurityGroupNode))
	g.Expect(requiredRoles).To(ContainElement(infrav1.SecurityGroupBastion))
}

func TestSecurityGroupDeleteOrderBastionLast(t *testing.T) {
	g := NewWithT(t)
	g.Expect(securityGroupDeleteOrder[len(securityGroupDeleteOrder)-1]).To(Equal(infrav1.SecurityGroupBastion))
}

func TestSecurityGroupInterfaceCompliance(t *testing.T) {
	_ = NewWithT(t)
	var svc interface {
		ReconcileSecurityGroups() error
		DeleteSecurityGroups() error
	} = &Service{}
	_ = svc
}

func newSDKError(code, message string) error {
	return &tea.SDKError{
		Code:    tea.String(code),
		Message: tea.String(message),
	}
}
