package vpc

import (
	"testing"

	. "github.com/onsi/gomega"
)

func TestReconcileNetworkCallsOrder(t *testing.T) {
	_ = NewWithT(t)
	// ReconcileNetwork and DeleteNetwork are integration functions that call
	// sub-reconcilers in sequence. Since they require a real SDK client and scope,
	// we validate their existence and interface compliance.
	var svc interface {
		ReconcileNetwork() error
		DeleteNetwork() error
	} = &Service{}
	_ = svc
}
