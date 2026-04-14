package ecs

import (
	"testing"

	. "github.com/onsi/gomega"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

func TestBastionValidation(t *testing.T) {
	g := NewWithT(t)

	b := &infrav1.Bastion{Enabled: true}
	g.Expect(b.Validate()).To(Succeed())

	b = &infrav1.Bastion{
		Enabled:             true,
		DisableIngressRules: true,
		AllowedCIDRBlocks:   infrav1.CidrBlocks{"10.0.0.0/8"},
	}
	g.Expect(b.Validate()).To(HaveOccurred())

	b = &infrav1.Bastion{
		Enabled:             true,
		DisableIngressRules: true,
	}
	g.Expect(b.Validate()).To(Succeed())
}

func TestBastionDefaults(t *testing.T) {
	g := NewWithT(t)

	b := &infrav1.Bastion{}
	infrav1.SetDefaultsBastion(b)
	g.Expect(b.InstanceType).To(Equal(infrav1.DefaultBastionInstanceType))
	g.Expect(b.AllowedCIDRBlocks).To(HaveLen(1))
}
