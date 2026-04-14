package controllers_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"sigs.k8s.io/cluster-api-provider-alicloud/v2/controllers"
)

var _ = Describe("ValidateNamesAndDisable", func() {
	allControllers := []string{"AliCloudCluster", "AliCloudMachine", "AliCloudMachineTemplate"}

	It("should return empty disabled set when no controllers are disabled", func() {
		disabled, err := controllers.ValidateNamesAndDisable(allControllers, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(disabled).To(BeEmpty())
	})

	It("should return disabled controllers when valid names are provided", func() {
		disabled, err := controllers.ValidateNamesAndDisable(allControllers, []string{"AliCloudMachine"})
		Expect(err).NotTo(HaveOccurred())
		Expect(disabled).To(HaveKey("AliCloudMachine"))
		Expect(disabled).NotTo(HaveKey("AliCloudCluster"))
	})

	It("should return error for unknown controller name", func() {
		_, err := controllers.ValidateNamesAndDisable(allControllers, []string{"UnknownController"})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("unknown controller name"))
	})

	It("should disable multiple controllers", func() {
		disabled, err := controllers.ValidateNamesAndDisable(allControllers, []string{"AliCloudCluster", "AliCloudMachine"})
		Expect(err).NotTo(HaveOccurred())
		Expect(disabled).To(HaveLen(2))
		Expect(disabled).To(HaveKey("AliCloudCluster"))
		Expect(disabled).To(HaveKey("AliCloudMachine"))
	})
})
