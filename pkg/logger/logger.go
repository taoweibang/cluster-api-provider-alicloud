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

package logger

import (
	"context"

	"github.com/go-logr/logr"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

type Wrapper = *wrapper

type wrapper struct {
	logr.Logger
}

func NewLogger(l logr.Logger) *wrapper {
	return &wrapper{Logger: l}
}

func (w *wrapper) WithValues(keysAndValues ...interface{}) *wrapper {
	return &wrapper{Logger: w.Logger.WithValues(keysAndValues...)}
}

func (w *wrapper) GetLogger() logr.Logger {
	return w.Logger
}

func FromContext(ctx context.Context) *wrapper {
	return &wrapper{Logger: log.FromContext(ctx)}
}
