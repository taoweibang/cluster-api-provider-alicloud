package controllers

import (
	"context"
	"testing"

	. "github.com/onsi/gomega"

	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/scope"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services"
)

func TestClusterReconcilerDefaultFactoriesPanicOnNilScope(t *testing.T) {
	g := NewWithT(t)

	r := &AliCloudClusterReconciler{}
	ctx := context.Background()

	g.Expect(func() { _, _ = r.getECSService(ctx, nil) }).To(Panic())
	g.Expect(func() { _, _ = r.getSLBService(ctx, nil) }).To(Panic())
	g.Expect(func() { _, _ = r.getVPCService(ctx, nil) }).To(Panic())
	g.Expect(func() { _, _ = r.getSecurityGroupService(ctx, nil) }).To(Panic())
}

func TestClusterReconcilerWithCustomFactories(t *testing.T) {
	g := NewWithT(t)

	var ecsCalled, vpcCalled, slbCalled, sgCalled bool
	r := &AliCloudClusterReconciler{
		ecsServiceFactory: func(_ context.Context, _ scope.ECSScope) (services.ECSInterface, error) {
			ecsCalled = true
			return nil, nil
		},
		vpcServiceFactory: func(_ context.Context, _ *scope.ClusterScope) (services.VPCInterface, error) {
			vpcCalled = true
			return nil, nil
		},
		slbServiceFactory: func(_ context.Context, _ scope.SLBScope) (services.SLBInterface, error) {
			slbCalled = true
			return nil, nil
		},
		securityGroupFactory: func(_ context.Context, _ *scope.ClusterScope) (services.SecurityGroupInterface, error) {
			sgCalled = true
			return nil, nil
		},
	}

	ctx := context.Background()
	_, err := r.getECSService(ctx, nil)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(ecsCalled).To(BeTrue())

	_, err = r.getVPCService(ctx, nil)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(vpcCalled).To(BeTrue())

	_, err = r.getSLBService(ctx, nil)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(slbCalled).To(BeTrue())

	_, err = r.getSecurityGroupService(ctx, nil)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(sgCalled).To(BeTrue())
}

func TestTagsChanged(t *testing.T) {
	g := NewWithT(t)

	g.Expect(tagsChanged(nil, map[string]string{"a": "1"})).To(BeTrue())
	g.Expect(tagsChanged(map[string]interface{}{"a": "1"}, map[string]string{"a": "1"})).To(BeFalse())
	g.Expect(tagsChanged(map[string]interface{}{"a": "1"}, map[string]string{"a": "2"})).To(BeTrue())
	g.Expect(tagsChanged(map[string]interface{}{"a": "1", "b": "2"}, map[string]string{"a": "1"})).To(BeTrue())
}

func TestPatchKey(t *testing.T) {
	g := NewWithT(t)

	key := patchKey("default", "test-machine")
	g.Expect(key.Namespace).To(Equal("default"))
	g.Expect(key.Name).To(Equal("test-machine"))
}
