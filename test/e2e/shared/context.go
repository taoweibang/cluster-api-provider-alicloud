//go:build e2e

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

package shared

import (
	"context"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"sigs.k8s.io/cluster-api/test/framework"
	"sigs.k8s.io/cluster-api/test/framework/bootstrap"
	"sigs.k8s.io/cluster-api/test/framework/clusterctl"
)

// Option represents an option to use when creating an e2e context.
type Option func(*E2EContext)

// NewE2EContext creates a new E2EContext with defaults.
func NewE2EContext(options ...Option) *E2EContext {
	ctx := &E2EContext{}
	ctx.Environment.Scheme = DefaultScheme()
	ctx.Environment.Namespaces = map[*corev1.Namespace]context.CancelFunc{}

	for _, opt := range options {
		opt(ctx)
	}

	return ctx
}

// E2EContext represents the context of the e2e test.
type E2EContext struct {
	Settings     Settings
	E2EConfig    *clusterctl.E2EConfig
	Environment  RuntimeEnvironment
	StartOfSuite time.Time
}

// Settings represents the test settings.
type Settings struct {
	ConfigPath         string
	UseExistingCluster bool
	ArtifactFolder     string
	DataFolder         string
	SkipCleanup        bool
	SourceTemplate     string
}

// RuntimeEnvironment represents the runtime environment of the test.
type RuntimeEnvironment struct {
	BootstrapClusterProvider bootstrap.ClusterProvider
	BootstrapClusterProxy    framework.ClusterProxy
	Namespaces               map[*corev1.Namespace]context.CancelFunc
	ClusterctlConfigPath     string
	Scheme                   *runtime.Scheme
}
