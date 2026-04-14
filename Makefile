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

GO_VERSION ?= 1.24.0
GO_DIRECTIVE_VERSION ?= 1.24.0

# Use GOPROXY environment variable if set
GOPROXY := $(shell go env GOPROXY)
ifeq ($(GOPROXY),)
GOPROXY := https://proxy.golang.org
endif
export GOPROXY
export DOCKER_BUILDKIT := 1

REPO_ROOT := $(shell pwd)
TOOLS_DIR := hack/tools
TOOLS_BIN_DIR := $(TOOLS_DIR)/bin
BIN_DIR := bin

REGISTRY ?= docker.io
IMAGE_NAME ?= webbertao/cluster-api-alicloud-controller
CONTROLLER_IMG ?= $(REGISTRY)/$(IMAGE_NAME)
TAG ?= dev
ARCH ?= $(shell go env GOARCH)

# Optional path to a PEM bundle for corporate TLS (go mod download during image build and
# controller HTTPS at runtime). When unset or the file is missing, the image uses default CAs only.
SSLFWD_TRUST_BUNDLE ?= sslfwd-trust-bundle.pem

MANIFEST_ROOT ?= config
# controller-gen writes raw CRDs here (no CAPI contract labels on disk).
CRD_BASES ?= $(MANIFEST_ROOT)/crd/bases
# Kustomize adds cluster.x-k8s.io/v1beta1 and v1beta2 contract labels; required by
# CAPI core for ref resolution and conversion (same pattern as CAPA config/crd/kustomization.yaml).
CRD_KUSTOMIZE ?= $(MANIFEST_ROOT)/crd
WEBHOOK_ROOT ?= $(MANIFEST_ROOT)/webhook
RBAC_ROOT ?= $(MANIFEST_ROOT)/rbac

CONTROLLER_GEN := $(TOOLS_BIN_DIR)/controller-gen
KUSTOMIZE := $(TOOLS_BIN_DIR)/kustomize
MOCKGEN := $(TOOLS_BIN_DIR)/mockgen
GOLANGCI_LINT := $(TOOLS_BIN_DIR)/golangci-lint
GOLANGCI_LINT_VERSION ?= v2.5.0
SETUP_ENVTEST_BIN := setup-envtest
SETUP_ENVTEST := $(abspath $(TOOLS_BIN_DIR)/$(SETUP_ENVTEST_BIN))
export KUBEBUILDER_ENVTEST_KUBERNETES_VERSION ?= 1.32.0

LDFLAGS := -s -w
ifdef VERSION
LDFLAGS += -X sigs.k8s.io/cluster-api-provider-alicloud/v2/version.gitVersion=$(VERSION)
endif

NAMESPACE ?= capali-system

export ACK_GINKGO_DEPRECATIONS := 1.16.4

.DEFAULT_GOAL := help

##@ General

.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Development

.PHONY: generate
generate: $(CONTROLLER_GEN) ## Generate code (deepcopy, defaults).
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./api/..." paths="./pkg/..." paths="./controlplane/..." paths="./exp/..."

.PHONY: manifests
manifests: $(CONTROLLER_GEN) ## Generate CRD, RBAC, and webhook manifests.
	$(CONTROLLER_GEN) crd rbac:roleName=manager-role webhook paths="./..." output:crd:artifacts:config=$(CRD_BASES) output:webhook:artifacts:config=$(WEBHOOK_ROOT) output:rbac:artifacts:config=$(RBAC_ROOT)

.PHONY: fmt
fmt: ## Run go fmt against code.
	go fmt ./...

.PHONY: vet
vet: ## Run go vet against code.
	go vet ./...

$(GOLANGCI_LINT):
	# golangci-lint pulls golang.org/x/*; prefer direct first when the corporate proxy returns truncated zips.
	GOPROXY=direct,$(GOPROXY) GOBIN=$(abspath $(TOOLS_BIN_DIR)) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

.PHONY: lint
lint: $(GOLANGCI_LINT) ## Run golangci-lint (see .golangci.yml).
	$(GOLANGCI_LINT) run

.PHONY: lint-fix
lint-fix: $(GOLANGCI_LINT) ## Run golangci-lint fmt and run --fix.
	$(GOLANGCI_LINT) fmt
	$(GOLANGCI_LINT) run --fix

.PHONY: verify
verify: fmt vet lint ## Quick static checks before push (fmt, vet, golangci-lint).

.PHONY: modules
modules: ## Run go mod tidy.
	go mod tidy

.PHONY: modules-ack
modules-ack: ## Add ACK SDK (cs-20151215/v7) directly from github.com (not cached in Artifactory proxy).
	GOPROXY=direct,$(GOPROXY) go get github.com/alibabacloud-go/cs-20151215/v7@v7.6.0
	$(MAKE) modules

.PHONY: generate-mocks
generate-mocks: $(MOCKGEN) ## Generate mocks.
	go generate ./pkg/cloud/services/...

##@ Build

.PHONY: build
build: fmt vet ## Build manager binary.
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/manager .

.PHONY: build-clusteralicloudadm
build-clusteralicloudadm: fmt vet ## Build clusteralicloudadm management utility (RAM role bootstrap, etc.).
	go build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/clusteralicloudadm ./cmd/clusteralicloudadm

.PHONY: run
run: fmt vet ## Run a controller from your host.
	go run ./main.go

.PHONY: docker-build
docker-build: ## Build docker image (BuildKit enabled). Optional: SSLFWD_TRUST_BUNDLE=/path/to.pem.
	@if [ -n "$(SSLFWD_TRUST_BUNDLE)" ] && [ -f "$(SSLFWD_TRUST_BUNDLE)" ]; then \
		cp "$(SSLFWD_TRUST_BUNDLE)" .docker-ca-context/sslfwd-trust-bundle.pem; \
		INSTALL_TRUST_BUNDLE=1; \
	else \
		touch .docker-ca-context/sslfwd-trust-bundle.pem; \
		INSTALL_TRUST_BUNDLE=0; \
	fi; \
	docker build \
		--build-arg builder_image=golang:$(GO_VERSION) \
		--build-arg goproxy="$(GOPROXY)" \
		--build-arg ARCH=$(ARCH) \
		--build-arg LDFLAGS="$(LDFLAGS)" \
		--build-arg INSTALL_TRUST_BUNDLE=$$INSTALL_TRUST_BUNDLE \
		-t $(CONTROLLER_IMG):$(TAG) .

.PHONY: docker-push
docker-push: ## Push docker image.
	docker push $(CONTROLLER_IMG):$(TAG)

##@ Test

.PHONY: test
test: generate fmt vet $(SETUP_ENVTEST) ## Run tests.
	KUBEBUILDER_ASSETS="$(shell $(SETUP_ENVTEST) use $(KUBEBUILDER_ENVTEST_KUBERNETES_VERSION) --bin-dir $(TOOLS_BIN_DIR) -p path)" \
		go test ./... -coverprofile cover.out

.PHONY: test-verbose
test-verbose: generate fmt vet $(SETUP_ENVTEST) ## Run tests verbosely.
	KUBEBUILDER_ASSETS="$(shell $(SETUP_ENVTEST) use $(KUBEBUILDER_ENVTEST_KUBERNETES_VERSION) --bin-dir $(TOOLS_BIN_DIR) -p path)" \
		go test -v ./... -coverprofile cover.out

GINKGO := $(TOOLS_BIN_DIR)/ginkgo
E2E_CONF_PATH ?= $(REPO_ROOT)/test/e2e/data/e2e_conf.yaml
E2E_ARTIFACTS ?= $(REPO_ROOT)/_artifacts
GINKGO_FOCUS ?=
GINKGO_SKIP ?=

$(GINKGO):
	GOBIN=$(abspath $(TOOLS_BIN_DIR)) go install github.com/onsi/ginkgo/v2/ginkgo@v2.28.1

.PHONY: test-e2e
test-e2e: docker-build $(GINKGO) $(KUSTOMIZE) ## Run e2e tests (requires AliCloud credentials).
	PATH="$(abspath $(TOOLS_BIN_DIR)):$(PATH)" \
	$(GINKGO) -v --trace --timeout=4h \
	  --tags=e2e \
	  $(if $(GINKGO_FOCUS),--focus="$(GINKGO_FOCUS)",) \
	  $(if $(GINKGO_SKIP),--skip="$(GINKGO_SKIP)",) \
	  ./test/e2e/suites/unmanaged/... -- \
	  -config-path="$(E2E_CONF_PATH)" \
	  -artifacts-folder="$(E2E_ARTIFACTS)" \
	  -data-folder="$(REPO_ROOT)/test/e2e/data"

.PHONY: test-e2e-argocd
test-e2e-argocd: ## Run only the ArgoCD App of Apps e2e test.
	$(MAKE) test-e2e GINKGO_FOCUS="\[argocd\]"

##@ Deployment

.PHONY: install
install: manifests $(KUSTOMIZE) ## Install CRDs into the K8s cluster specified in ~/.kube/config.
	$(KUSTOMIZE) build $(CRD_KUSTOMIZE) | kubectl apply -f -

.PHONY: uninstall
uninstall: manifests $(KUSTOMIZE) ## Uninstall CRDs from the K8s cluster specified in ~/.kube/config.
	$(KUSTOMIZE) build $(CRD_KUSTOMIZE) | kubectl delete --ignore-not-found -f -

.PHONY: deploy
deploy: manifests $(KUSTOMIZE) ## Deploy controller to the K8s cluster specified in ~/.kube/config.
	cd config/manager && $(abspath $(KUSTOMIZE)) edit set image $(CONTROLLER_IMG)=$(CONTROLLER_IMG):$(TAG)
	$(KUSTOMIZE) build config/default | kubectl apply --server-side --force-conflicts -f -

.PHONY: undeploy
undeploy: $(KUSTOMIZE) ## Undeploy controller from the K8s cluster specified in ~/.kube/config.
	$(KUSTOMIZE) build config/default | kubectl delete --ignore-not-found -f -

##@ Tools

$(CONTROLLER_GEN):
	GOBIN=$(abspath $(TOOLS_BIN_DIR)) go install sigs.k8s.io/controller-tools/cmd/controller-gen@v0.18.0

$(KUSTOMIZE):
	GOBIN=$(abspath $(TOOLS_BIN_DIR)) go install sigs.k8s.io/kustomize/kustomize/v5@v5.6.0

$(MOCKGEN):
	GOBIN=$(abspath $(TOOLS_BIN_DIR)) go install github.com/golang/mock/mockgen@v1.6.0

$(SETUP_ENVTEST):
	GOBIN=$(abspath $(TOOLS_BIN_DIR)) go install sigs.k8s.io/controller-runtime/tools/setup-envtest@release-0.20

.PHONY: clean
clean: ## Clean build artifacts.
	rm -rf $(BIN_DIR) $(TOOLS_BIN_DIR) cover.out

##@ Helm

HELM_CHART_DIR ?= hack/charts/capali

.PHONY: helm-deploy
helm-deploy: manifests ## Deploy CAPALI via Helm (includes cluster-api-operator).
	helm dependency update $(HELM_CHART_DIR)
	helm install capali $(HELM_CHART_DIR) \
		--create-namespace -n $(NAMESPACE) \
		--wait --timeout 180s

.PHONY: helm-undeploy
helm-undeploy: ## Uninstall the CAPALI Helm release.
	helm uninstall capali -n $(NAMESPACE)

.PHONY: helm-template
helm-template: ## Render Helm templates locally (dry-run).
	helm dependency update $(HELM_CHART_DIR)
	helm template capali $(HELM_CHART_DIR) --namespace $(NAMESPACE)

##@ Release

.PHONY: release-manifests
release-manifests: manifests $(KUSTOMIZE) ## Generate release manifests.
	mkdir -p out
	cd config/manager && $(abspath $(KUSTOMIZE)) edit set image $(CONTROLLER_IMG)=$(CONTROLLER_IMG):$(TAG)
	$(KUSTOMIZE) build config/default > out/infrastructure-components.yaml
