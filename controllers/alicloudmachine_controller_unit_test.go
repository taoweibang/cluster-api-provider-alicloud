package controllers

import (
	"context"
	"testing"

	. "github.com/onsi/gomega"

	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/scope"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services"
)

func TestMachineReconcilerDefaultFactoriesPanicOnNilScope(t *testing.T) {
	g := NewWithT(t)

	r := &AliCloudMachineReconciler{}
	ctx := context.Background()

	g.Expect(func() { _, _ = r.getECSServiceForMachine(ctx, nil) }).To(Panic())
	g.Expect(func() { _, _ = r.getSLBServiceForMachine(ctx, nil) }).To(Panic())
}

func TestMachineReconcilerWithCustomFactories(t *testing.T) {
	g := NewWithT(t)

	var ecsCalled, slbCalled bool
	r := &AliCloudMachineReconciler{
		ecsServiceFactory: func(_ context.Context, _ scope.ECSScope) (services.ECSInterface, error) {
			ecsCalled = true
			return nil, nil
		},
		slbServiceFactory: func(_ context.Context, _ scope.SLBScope) (services.SLBInterface, error) {
			slbCalled = true
			return nil, nil
		},
	}

	ctx := context.Background()
	_, err := r.getECSServiceForMachine(ctx, nil)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(ecsCalled).To(BeTrue())

	_, err = r.getSLBServiceForMachine(ctx, nil)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(slbCalled).To(BeTrue())
}
