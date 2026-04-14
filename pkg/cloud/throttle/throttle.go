/*
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package throttle

import (
	"context"
	"sync"

	"golang.org/x/time/rate"
)

// ServiceLimiter holds per-service token-bucket rate limiters so that we do not
// exceed AliCloud API rate limits.
type ServiceLimiter struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
	rps      rate.Limit
	burst    int
}

// NewServiceLimiter creates a ServiceLimiter with the given requests-per-second
// and burst size defaults.
func NewServiceLimiter(rps float64, burst int) *ServiceLimiter {
	return &ServiceLimiter{
		limiters: make(map[string]*rate.Limiter),
		rps:      rate.Limit(rps),
		burst:    burst,
	}
}

func (s *ServiceLimiter) limiter(service string) *rate.Limiter {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l, ok := s.limiters[service]; ok {
		return l
	}
	l := rate.NewLimiter(s.rps, s.burst)
	s.limiters[service] = l
	return l
}

// Wait blocks until the rate limiter for the given service allows one event
// or the context is cancelled.
func (s *ServiceLimiter) Wait(ctx context.Context, service string) error {
	return s.limiter(service).Wait(ctx)
}

// SetServiceLimit overrides the default rate limit for a specific service.
func (s *ServiceLimiter) SetServiceLimit(service string, rps float64, burst int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limiters[service] = rate.NewLimiter(rate.Limit(rps), burst)
}
