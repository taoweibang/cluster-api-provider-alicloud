package vpc

import (
	"fmt"
	"testing"

	"github.com/alibabacloud-go/tea/tea"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
)

func TestVPCIsNotFound(t *testing.T) {
	g := NewWithT(t)

	g.Expect(IsNotFound(newSDKError("InvalidVpcId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsNotFound(newSDKError("InvalidVSwitchId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsNotFound(newSDKError("InvalidNatGatewayId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsNotFound(newSDKError("Throttling", "throttled"))).To(BeFalse())
	g.Expect(IsNotFound(fmt.Errorf("random error"))).To(BeFalse())
}

func TestVPCIsTerminal(t *testing.T) {
	g := NewWithT(t)

	g.Expect(IsTerminal(newSDKError("InvalidVpcId.NotFound", "not found"))).To(BeTrue())
	g.Expect(IsTerminal(newSDKError("InvalidParameterValue", "bad param"))).To(BeTrue())
	g.Expect(IsTerminal(newSDKError("Throttling", "throttled"))).To(BeFalse())
}

func TestVPCIsRetryable(t *testing.T) {
	g := NewWithT(t)

	g.Expect(IsRetryable(newSDKError("Throttling", "throttled"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("ServiceUnavailable", "unavailable"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("InternalError", "internal"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("TaskConflict", "conflict"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("OperationConflict", "conflict"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("IncorrectStatus", "incorrect"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("IncorrectStatus.NatGateway", "deleting"))).To(BeTrue())
	g.Expect(IsRetryable(newSDKError("InvalidVpcId.NotFound", "not found"))).To(BeFalse())
}

func TestIsNATGatewayDeletingAtAPI(t *testing.T) {
	g := NewWithT(t)
	g.Expect(IsNATGatewayDeletingAtAPI(newSDKError("IncorrectStatus.NatGateway", "being deleted"))).To(BeTrue())
	g.Expect(IsNATGatewayDeletingAtAPI(newSDKError("IncorrectStatus", "other"))).To(BeFalse())
	g.Expect(IsNATGatewayDeletingAtAPI(newSDKError("Throttling", "slow"))).To(BeFalse())
}

func TestIsDependencyViolationNetworkInterface(t *testing.T) {
	g := NewWithT(t)

	sdkErr := newSDKError("DependencyViolation.NetworkInterface", "eni attached")
	g.Expect(IsDependencyViolationNetworkInterface(sdkErr)).To(BeTrue())
	g.Expect(IsDependencyViolationNetworkInterface(errors.Wrap(sdkErr, "deleting VSwitch"))).To(BeTrue())
	g.Expect(IsDependencyViolationNetworkInterface(fmt.Errorf("wrap: %w", sdkErr))).To(BeTrue())
	g.Expect(IsDependencyViolationNetworkInterface(newSDKError("Throttling", "slow"))).To(BeFalse())
	g.Expect(IsDependencyViolationNetworkInterface(fmt.Errorf("random"))).To(BeFalse())
	g.Expect(IsDependencyViolationNetworkInterface(fmt.Errorf("wrap: %v", errors.Wrap(newSDKError("DependencyViolation.NetworkInterface", "eni"), "inner")))).To(BeTrue())
}

func newSDKError(code, message string) error {
	return &tea.SDKError{
		Code:    tea.String(code),
		Message: tea.String(message),
	}
}
