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

// Package mock_services provides generated GoMock implementations of the CAPALI service interfaces.
// Run go generate to regenerate this mock. //nolint:revive
//
//go:generate ../../../../hack/tools/bin/mockgen -destination ecs_interface_mock.go -package mock_services sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services ECSInterface
//go:generate /usr/bin/env bash -c "cat ../../../../hack/boilerplate/boilerplate.generatego.txt ecs_interface_mock.go > _ecs_interface_mock.go && mv _ecs_interface_mock.go ecs_interface_mock.go"
//go:generate ../../../../hack/tools/bin/mockgen -destination vpc_interface_mock.go -package mock_services sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services VPCInterface
//go:generate /usr/bin/env bash -c "cat ../../../../hack/boilerplate/boilerplate.generatego.txt vpc_interface_mock.go > _vpc_interface_mock.go && mv _vpc_interface_mock.go vpc_interface_mock.go"
//go:generate ../../../../hack/tools/bin/mockgen -destination slb_interface_mock.go -package mock_services sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services SLBInterface
//go:generate /usr/bin/env bash -c "cat ../../../../hack/boilerplate/boilerplate.generatego.txt slb_interface_mock.go > _slb_interface_mock.go && mv _slb_interface_mock.go slb_interface_mock.go"
//go:generate ../../../../hack/tools/bin/mockgen -destination securitygroup_interface_mock.go -package mock_services sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services SecurityGroupInterface
//go:generate /usr/bin/env bash -c "cat ../../../../hack/boilerplate/boilerplate.generatego.txt securitygroup_interface_mock.go > _securitygroup_interface_mock.go && mv _securitygroup_interface_mock.go securitygroup_interface_mock.go"
//go:generate ../../../../hack/tools/bin/mockgen -destination ack_interface_mock.go -package mock_services sigs.k8s.io/cluster-api-provider-alicloud/v2/pkg/cloud/services ACKInterface
//go:generate /usr/bin/env bash -c "cat ../../../../hack/boilerplate/boilerplate.generatego.txt ack_interface_mock.go > _ack_interface_mock.go && mv _ack_interface_mock.go ack_interface_mock.go"
package mock_services //nolint:stylecheck
