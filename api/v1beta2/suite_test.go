package v1beta2_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestV1beta2(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "api/v1beta2 Suite")
}
