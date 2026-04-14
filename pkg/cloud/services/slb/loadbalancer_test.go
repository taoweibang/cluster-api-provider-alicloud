package slb

import (
	"fmt"
	"testing"

	"github.com/alibabacloud-go/tea/tea"
	. "github.com/onsi/gomega"
)

func TestSLBIsNotFound(t *testing.T) {
	g := NewWithT(t)

	g.Expect(IsNotFound(newSDKError("InvalidLoadBalancerId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsNotFound(newSDKError("InvalidBackendServerId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsNotFound(newSDKError("Throttling", "throttled"))).To(BeFalse())
	g.Expect(IsNotFound(fmt.Errorf("random error"))).To(BeFalse())
}

func TestSLBIsTerminal(t *testing.T) {
	g := NewWithT(t)

	g.Expect(IsTerminal(newSDKError("InvalidLoadBalancerId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsTerminal(newSDKError("InvalidParameter", "bad param"))).To(BeTrue())
	g.Expect(IsTerminal(newSDKError("InvalidParameterValue", "bad param value"))).To(BeTrue())
	g.Expect(IsTerminal(newSDKError("Throttling", "throttled"))).To(BeFalse())
}

func TestSLBIsRetryable(t *testing.T) {
	g := NewWithT(t)

	g.Expect(IsRetryable(newSDKError("Throttling", "throttled"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("ServiceUnavailable", "unavailable"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("InternalError", "internal"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("OperationBusy", "busy"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("InvalidLoadBalancerId.NotFound", "not found"))).To(BeFalse())
}

func TestSLBInterfaceCompliance(t *testing.T) {
	_ = NewWithT(t)
	var svc interface {
		RegisterInstanceWithLoadBalancer(instanceID string) error
		DeregisterInstanceFromLoadBalancer(instanceID string) error
		IsInstanceRegisteredWithLoadBalancer(instanceID string) (bool, error)
	} = &Service{}
	_ = svc
}

func newSDKError(code, message string) error {
	return &tea.SDKError{
		Code:    tea.String(code),
		Message: tea.String(message),
	}
}
