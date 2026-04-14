package v1beta2_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

var _ = Describe("VSwitches", func() {
	var vswitches infrav1.VSwitches

	BeforeEach(func() {
		vswitches = infrav1.VSwitches{
			{ID: "vsw-pub-1", CIDRBlock: "10.0.1.0/24", ZoneID: "cn-hangzhou-a", IsPublic: true},
			{ID: "vsw-priv-1", CIDRBlock: "10.0.2.0/24", ZoneID: "cn-hangzhou-a", IsPublic: false},
			{ID: "vsw-pub-2", CIDRBlock: "10.0.3.0/24", ZoneID: "cn-hangzhou-b", IsPublic: true},
			{ID: "vsw-priv-2", CIDRBlock: "10.0.4.0/24", ZoneID: "cn-hangzhou-b", IsPublic: false, Tags: infrav1.Tags{infrav1.NameAliCloudVSwitchAssociation: infrav1.SecondaryVSwitchTagValue}},
		}
	})

	Context("FilterPrivate", func() {
		It("should return only private VSwitches", func() {
			priv := vswitches.FilterPrivate()
			Expect(priv).To(HaveLen(2))
			for _, v := range priv {
				Expect(v.IsPublic).To(BeFalse())
			}
		})
	})

	Context("FilterPublic", func() {
		It("should return only public VSwitches", func() {
			pub := vswitches.FilterPublic()
			Expect(pub).To(HaveLen(2))
			for _, v := range pub {
				Expect(v.IsPublic).To(BeTrue())
			}
		})
	})

	Context("FilterByZone", func() {
		It("should return VSwitches in the specified zone", func() {
			zoneA := vswitches.FilterByZone("cn-hangzhou-a")
			Expect(zoneA).To(HaveLen(2))
		})

		It("should return empty for unknown zone", func() {
			Expect(vswitches.FilterByZone("cn-hangzhou-z")).To(BeEmpty())
		})
	})

	Context("FilterNonCni", func() {
		It("should exclude CNI-tagged VSwitches", func() {
			nonCni := vswitches.FilterNonCni()
			Expect(nonCni).To(HaveLen(3))
		})
	})

	Context("FindByID", func() {
		It("should find VSwitch by ID", func() {
			found := vswitches.FindByID("vsw-pub-1")
			Expect(found).NotTo(BeNil())
			Expect(found.ID).To(Equal("vsw-pub-1"))
		})

		It("should return nil for unknown ID", func() {
			Expect(vswitches.FindByID("unknown")).To(BeNil())
		})
	})

	Context("FindEqual", func() {
		It("should find VSwitch by matching ID", func() {
			spec := &infrav1.VSwitchSpec{ID: "vsw-priv-1"}
			found := vswitches.FindEqual(spec)
			Expect(found).NotTo(BeNil())
			Expect(found.CIDRBlock).To(Equal("10.0.2.0/24"))
		})

		It("should find VSwitch by matching CIDR", func() {
			spec := &infrav1.VSwitchSpec{CIDRBlock: "10.0.3.0/24"}
			found := vswitches.FindEqual(spec)
			Expect(found).NotTo(BeNil())
			Expect(found.ID).To(Equal("vsw-pub-2"))
		})

		It("should return nil when no match", func() {
			spec := &infrav1.VSwitchSpec{ID: "no-match", CIDRBlock: "192.168.0.0/16"}
			Expect(vswitches.FindEqual(spec)).To(BeNil())
		})
	})

	Context("ToMap", func() {
		It("should convert VSwitches to map by ID", func() {
			m := vswitches.ToMap()
			Expect(m).To(HaveLen(4))
			Expect(m["vsw-pub-1"]).NotTo(BeNil())
		})
	})

	Context("IDs", func() {
		It("should return all IDs", func() {
			ids := vswitches.IDs()
			Expect(ids).To(HaveLen(4))
			Expect(ids).To(ContainElement("vsw-pub-1"))
		})
	})

	Context("HasPublicVSwitch", func() {
		It("should return true when public VSwitches exist", func() {
			Expect(vswitches.HasPublicVSwitch()).To(BeTrue())
		})

		It("should return false when no public VSwitches", func() {
			priv := vswitches.FilterPrivate()
			Expect(priv.HasPublicVSwitch()).To(BeFalse())
		})
	})

	Context("GetUniqueZones", func() {
		It("should return unique zones", func() {
			zones := vswitches.GetUniqueZones()
			Expect(zones).To(HaveLen(2))
			Expect(zones).To(ContainElement("cn-hangzhou-a"))
			Expect(zones).To(ContainElement("cn-hangzhou-b"))
		})
	})

	Context("GetResourceID", func() {
		It("should return ResourceID when set", func() {
			v := &infrav1.VSwitchSpec{ID: "placeholder", ResourceID: "vsw-real-123"}
			Expect(v.GetResourceID()).To(Equal("vsw-real-123"))
		})

		It("should return ID when ResourceID is empty", func() {
			v := &infrav1.VSwitchSpec{ID: "placeholder"}
			Expect(v.GetResourceID()).To(Equal("placeholder"))
		})
	})
})

var _ = Describe("SLBScheme", func() {
	It("should convert to string", func() {
		Expect(infrav1.SLBSchemeInternet.String()).To(Equal("internet"))
		Expect(infrav1.SLBSchemeIntranet.String()).To(Equal("intranet"))
	})

	It("should compare equality correctly", func() {
		scheme := infrav1.SLBSchemeInternet
		Expect(infrav1.SLBSchemeInternet.Equals(&scheme)).To(BeTrue())
		other := infrav1.SLBSchemeIntranet
		Expect(infrav1.SLBSchemeInternet.Equals(&other)).To(BeFalse())
		Expect(infrav1.SLBSchemeInternet.Equals(nil)).To(BeFalse())
	})
})

var _ = Describe("IngressRule", func() {
	Context("Equals", func() {
		It("should compare equal rules", func() {
			r1 := &infrav1.IngressRule{
				Description: "SSH",
				Protocol:    infrav1.SecurityGroupProtocolTCP,
				FromPort:    22,
				ToPort:      22,
				CidrBlocks:  []string{"0.0.0.0/0"},
			}
			r2 := &infrav1.IngressRule{
				Description: "SSH",
				Protocol:    infrav1.SecurityGroupProtocolTCP,
				FromPort:    22,
				ToPort:      22,
				CidrBlocks:  []string{"0.0.0.0/0"},
			}
			Expect(r1.Equals(r2)).To(BeTrue())
		})

		It("should detect different ports", func() {
			r1 := &infrav1.IngressRule{Description: "test", Protocol: infrav1.SecurityGroupProtocolTCP, FromPort: 80, ToPort: 80}
			r2 := &infrav1.IngressRule{Description: "test", Protocol: infrav1.SecurityGroupProtocolTCP, FromPort: 443, ToPort: 443}
			Expect(r1.Equals(r2)).To(BeFalse())
		})

		It("should detect different CIDR blocks", func() {
			r1 := &infrav1.IngressRule{Description: "test", Protocol: infrav1.SecurityGroupProtocolTCP, FromPort: 22, ToPort: 22, CidrBlocks: []string{"10.0.0.0/8"}}
			r2 := &infrav1.IngressRule{Description: "test", Protocol: infrav1.SecurityGroupProtocolTCP, FromPort: 22, ToPort: 22, CidrBlocks: []string{"0.0.0.0/0"}}
			Expect(r1.Equals(r2)).To(BeFalse())
		})
	})

	Context("IngressRules.Difference", func() {
		It("should return rules not in other set", func() {
			r1 := infrav1.IngressRules{
				{Description: "SSH", Protocol: infrav1.SecurityGroupProtocolTCP, FromPort: 22, ToPort: 22},
				{Description: "HTTP", Protocol: infrav1.SecurityGroupProtocolTCP, FromPort: 80, ToPort: 80},
			}
			r2 := infrav1.IngressRules{
				{Description: "SSH", Protocol: infrav1.SecurityGroupProtocolTCP, FromPort: 22, ToPort: 22},
			}
			diff := r1.Difference(r2)
			Expect(diff).To(HaveLen(1))
			Expect(diff[0].Description).To(Equal("HTTP"))
		})
	})
})

var _ = Describe("CidrBlocks", func() {
	It("should filter IPv4 blocks", func() {
		cidrs := infrav1.CidrBlocks{"10.0.0.0/8", "fd00::/64", "192.168.0.0/16"}
		Expect(cidrs.IPv4CidrBlocks()).To(Equal(infrav1.CidrBlocks{"10.0.0.0/8", "192.168.0.0/16"}))
	})

	It("should filter IPv6 blocks", func() {
		cidrs := infrav1.CidrBlocks{"10.0.0.0/8", "fd00::/64", "2001:db8::/32"}
		Expect(cidrs.IPv6CidrBlocks()).To(Equal(infrav1.CidrBlocks{"fd00::/64", "2001:db8::/32"}))
	})
})
