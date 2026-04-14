package throttle

import (
	"context"
	"testing"

	. "github.com/onsi/gomega"
)

func TestNewServiceLimiter(t *testing.T) {
	g := NewWithT(t)

	limiter := NewServiceLimiter(10.0, 5)
	g.Expect(limiter).NotTo(BeNil())
	g.Expect(limiter.limiters).To(BeEmpty())
	g.Expect(limiter.burst).To(Equal(5))
}

func TestWait(t *testing.T) {
	g := NewWithT(t)

	limiter := NewServiceLimiter(100.0, 10)

	err := limiter.Wait(context.Background(), "ecs")
	g.Expect(err).NotTo(HaveOccurred())

	err = limiter.Wait(context.Background(), "vpc")
	g.Expect(err).NotTo(HaveOccurred())

	g.Expect(limiter.limiters).To(HaveLen(2))
}

func TestWaitCancelledContext(t *testing.T) {
	g := NewWithT(t)

	limiter := NewServiceLimiter(0.001, 1)

	limiter.Wait(context.Background(), "ecs")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := limiter.Wait(ctx, "ecs")
	g.Expect(err).To(HaveOccurred())
}

func TestSetServiceLimit(t *testing.T) {
	g := NewWithT(t)

	limiter := NewServiceLimiter(10.0, 5)

	limiter.SetServiceLimit("ecs", 50.0, 20)
	g.Expect(limiter.limiters).To(HaveKey("ecs"))

	err := limiter.Wait(context.Background(), "ecs")
	g.Expect(err).NotTo(HaveOccurred())
}

func TestLimiterReuse(t *testing.T) {
	g := NewWithT(t)

	limiter := NewServiceLimiter(100.0, 10)

	limiter.Wait(context.Background(), "ecs")
	limiter.Wait(context.Background(), "ecs")

	g.Expect(limiter.limiters).To(HaveLen(1))
}
