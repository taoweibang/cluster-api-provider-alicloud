#!/usr/bin/env bash

# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

set -o errexit
set -o nounset
set -o pipefail

version::get_version_vars() {
    GIT_COMMIT="$(git rev-parse HEAD 2>/dev/null || echo "unknown")"
    if git_status=$(git status --porcelain 2>/dev/null) && [[ -z ${git_status} ]]; then
        GIT_TREE_STATE="clean"
    else
        GIT_TREE_STATE="dirty"
    fi
    GIT_VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo "v0.0.0-dev")"
    BUILD_DATE="$(date -u +'%Y-%m-%dT%H:%M:%SZ')"
}

version::ldflags() {
    version::get_version_vars
    local -a ldflags
    function add_ld() { ldflags+=(-X "sigs.k8s.io/cluster-api-provider-alicloud/v2/version.${1}=${2}"); }
    add_ld "gitVersion"   "${GIT_VERSION}"
    add_ld "gitCommit"    "${GIT_COMMIT}"
    add_ld "gitTreeState" "${GIT_TREE_STATE}"
    add_ld "buildDate"    "${BUILD_DATE}"
    echo "${ldflags[*]-}"
}
