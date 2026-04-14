package ecs

import (
	"fmt"
	"testing"

	"github.com/alibabacloud-go/tea/tea"
	. "github.com/onsi/gomega"
)

func TestIsNotFound(t *testing.T) {
	g := NewWithT(t)

	g.Expect(IsNotFound(newSDKError("InvalidInstanceId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsNotFound(newSDKError("InvalidVpcId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsNotFound(newSDKError("Throttling", "throttled"))).To(BeFalse())
	g.Expect(IsNotFound(fmt.Errorf("random error"))).To(BeFalse())
}

func TestIsTerminal(t *testing.T) {
	g := NewWithT(t)

	g.Expect(IsTerminal(newSDKError("InvalidVpcId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsTerminal(newSDKError("InvalidInstanceId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsTerminal(newSDKError("InvalidParameterValue", "bad param"))).To(BeTrue())
	g.Expect(IsTerminal(newSDKError("Throttling", "throttled"))).To(BeFalse())
	g.Expect(IsTerminal(fmt.Errorf("random error"))).To(BeFalse())
}

func TestIsRetryable(t *testing.T) {
	g := NewWithT(t)

	g.Expect(IsRetryable(newSDKError("Throttling", "throttled"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("ServiceUnavailable", "unavailable"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("InternalError", "internal"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("TaskConflict", "conflict"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("OperationConflict", "conflict"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("InvalidInstanceId.NotFound", "not found"))).To(BeFalse())
	g.Expect(IsRetryable(fmt.Errorf("random error"))).To(BeFalse())
}

func newSDKError(code, message string) error {
	return &tea.SDKError{
		Code:    tea.String(code),
		Message: tea.String(message),
	}
}
