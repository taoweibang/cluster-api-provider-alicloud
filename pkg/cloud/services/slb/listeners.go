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

package slb

import (
	"context"

	slbsdk "github.com/alibabacloud-go/slb-20140515/v4/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/pkg/errors"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

// reconcileListeners ensures the TCP listener for port 6443 exists on the SLB.
func (s *Service) reconcileListeners(_ context.Context, slbID string) error {
	s.scope.Info("Reconciling SLB listeners", "slb-id", slbID)

	apiServerPort := s.scope.APIServerPort()

	healthCheckInterval := int32(infrav1.DefaultAPIServerHealthCheckIntervalSec)
	healthCheckTimeout := int32(infrav1.DefaultAPIServerHealthCheckTimeoutSec)
	healthyThreshold := int32(infrav1.DefaultAPIServerHealthThresholdCount)
	unhealthyThreshold := int32(infrav1.DefaultAPIServerUnhealthThresholdCount)

	slbSpec := s.scope.ControlPlaneLoadBalancer()
	if slbSpec != nil && slbSpec.HealthCheck != nil {
		if slbSpec.HealthCheck.IntervalSeconds != nil {
			healthCheckInterval = int32(*slbSpec.HealthCheck.IntervalSeconds)
		}
		if slbSpec.HealthCheck.TimeoutSeconds != nil {
			healthCheckTimeout = int32(*slbSpec.HealthCheck.TimeoutSeconds)
		}
		if slbSpec.HealthCheck.HealthyThreshold != nil {
			healthyThreshold = int32(*slbSpec.HealthCheck.HealthyThreshold)
		}
		if slbSpec.HealthCheck.UnhealthyThreshold != nil {
			unhealthyThreshold = int32(*slbSpec.HealthCheck.UnhealthyThreshold)
		}
	}

	request := &slbsdk.CreateLoadBalancerTCPListenerRequest{
		RegionId:                  tea.String(s.scope.Region()),
		LoadBalancerId:            tea.String(slbID),
		ListenerPort:              tea.Int32(apiServerPort),
		BackendServerPort:         tea.Int32(apiServerPort),
		Bandwidth:                 tea.Int32(-1),
		HealthCheckConnectPort:    tea.Int32(apiServerPort),
		HealthyThreshold:          tea.Int32(healthyThreshold),
		UnhealthyThreshold:        tea.Int32(unhealthyThreshold),
		HealthCheckInterval:       tea.Int32(healthCheckInterval),
		HealthCheckConnectTimeout: tea.Int32(healthCheckTimeout),
	}

	_, err := s.client.CreateLoadBalancerTCPListener(request)
	if err != nil {
		code := sdkErrorCode(err)
		if code == "DuplicateListener" || code == "ListenerAlreadyExists" {
			s.scope.Info("TCP listener already exists", "port", apiServerPort)
			return s.startListener(slbID, apiServerPort)
		}
		return errors.Wrapf(err, "creating TCP listener on port %d", apiServerPort)
	}

	s.scope.Info("Created TCP listener", "port", apiServerPort)

	if err := s.startListener(slbID, apiServerPort); err != nil {
		return err
	}

	if slbSpec != nil {
		for _, listener := range slbSpec.AdditionalListeners {
			if err := s.createAdditionalListener(slbID, listener); err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *Service) startListener(slbID string, port int32) error {
	request := &slbsdk.StartLoadBalancerListenerRequest{
		RegionId:       tea.String(s.scope.Region()),
		LoadBalancerId: tea.String(slbID),
		ListenerPort:   tea.Int32(port),
	}

	_, err := s.client.StartLoadBalancerListener(request)
	if err != nil {
		code := sdkErrorCode(err)
		if code == "ListenerAlreadyStarted" {
			return nil
		}
		return errors.Wrapf(err, "starting listener on port %d", port)
	}

	return nil
}

func (s *Service) createAdditionalListener(slbID string, listener infrav1.SLBListenerSpec) error {
	s.scope.Info("Creating additional listener", "port", listener.Port, "protocol", listener.Protocol)

	request := &slbsdk.CreateLoadBalancerTCPListenerRequest{
		RegionId:          tea.String(s.scope.Region()),
		LoadBalancerId:    tea.String(slbID),
		ListenerPort:      tea.Int32(int32(listener.Port)),
		BackendServerPort: tea.Int32(int32(listener.BackendServerPort)),
		Bandwidth:         tea.Int32(-1),
	}

	if listener.HealthCheck != nil {
		request.HealthCheckConnectPort = tea.Int32(int32(listener.BackendServerPort))
		if listener.HealthCheck.HealthyThreshold != nil {
			request.HealthyThreshold = tea.Int32(int32(*listener.HealthCheck.HealthyThreshold))
		}
		if listener.HealthCheck.UnhealthyThreshold != nil {
			request.UnhealthyThreshold = tea.Int32(int32(*listener.HealthCheck.UnhealthyThreshold))
		}
	}

	_, err := s.client.CreateLoadBalancerTCPListener(request)
	if err != nil {
		code := sdkErrorCode(err)
		if code == "DuplicateListener" || code == "ListenerAlreadyExists" {
			return nil
		}
		return errors.Wrapf(err, "creating additional listener on port %d", listener.Port)
	}

	return s.startListener(slbID, int32(listener.Port))
}
