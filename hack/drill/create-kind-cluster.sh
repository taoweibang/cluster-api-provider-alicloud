#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

KIND_CLUSTER_NAME="${KIND_CLUSTER_NAME:-capali-test}"
KIND_NODE_IMAGE="${KIND_NODE_IMAGE:-kindest/node:v1.29.2}"
CERT_MANAGER_VERSION="${CERT_MANAGER_VERSION:-v1.17.1}"
CERT_MANAGER_DEPLOYMENT_WAIT_TIMEOUT="${CERT_MANAGER_DEPLOYMENT_WAIT_TIMEOUT:-180s}"
# Cluster API core + kubeadm providers: pin to CAPI 1.11 for contract v1beta2 (matches templates/*.yaml
# and test/e2e/data/shared/capi/v1.11/metadata.yaml). Older clusterctl defaults (e.g. 1.10) only serve
# cluster.x-k8s.io/v1beta1 and break kubectl apply on this repo's manifests.
CAPI_PROVIDER_VERSION="${CAPI_PROVIDER_VERSION:-v1.11.4}"
CAPI_DEPLOYMENT_WAIT_TIMEOUT="${CAPI_DEPLOYMENT_WAIT_TIMEOUT:-180s}"
CAPALI_DEPLOYMENT_WAIT_TIMEOUT="${CAPALI_DEPLOYMENT_WAIT_TIMEOUT:-180s}"

# ---------------------------------------------------------------------------
# Corporate CA: load configuration and helper functions from corp-ca.sh.
# Source corp-ca.env if it exists (local overrides, never committed).
# ---------------------------------------------------------------------------
# shellcheck source=hack/drill/corp-ca.sh
source "${SCRIPT_DIR}/corp-ca.sh"

if [ -f "${SCRIPT_DIR}/corp-ca.env" ]; then
  # shellcheck source=/dev/null
  source "${SCRIPT_DIR}/corp-ca.env"
fi

# ---------------------------------------------------------------------------
# Legacy env-var shim: KIND_CORP_CA_BUNDLE and KIND_SKIP_CORP_CA were used in
# earlier versions of this script.  Map them to the canonical names so that
# existing env exports continue to work without changes.
# ---------------------------------------------------------------------------
if [ -n "${KIND_CORP_CA_BUNDLE:-}" ] && [ -z "${CORP_CA_BUNDLE:-}" ]; then
  export CORP_CA_BUNDLE="${KIND_CORP_CA_BUNDLE}"
fi
if [ -n "${KIND_SKIP_CORP_CA:-}" ] && [ -z "${CORP_CA_SKIP:-}" ]; then
  export CORP_CA_SKIP="${KIND_SKIP_CORP_CA}"
fi

if ! command -v clusterctl >/dev/null 2>&1; then
  echo "ERROR: clusterctl is required to install Cluster API core providers." >&2
  exit 1
fi

if ! command -v docker >/dev/null 2>&1; then
  echo "ERROR: docker is required (Kind nodes are Docker containers)." >&2
  exit 1
fi

echo "==> Creating Kind cluster '${KIND_CLUSTER_NAME}'..."
if kind get clusters 2>/dev/null | grep -q "^${KIND_CLUSTER_NAME}$"; then
  echo "    Kind cluster '${KIND_CLUSTER_NAME}' already exists, skipping creation."
else
  kind create cluster --name "${KIND_CLUSTER_NAME}" --image "${KIND_NODE_IMAGE}" --wait 5m
fi

echo "==> Waiting for cluster to be ready..."
kubectl wait --for=condition=Ready nodes --all --timeout=120s

install_corp_ca_on_kind_nodes

echo "==> Installing cert-manager ${CERT_MANAGER_VERSION}..."
kubectl apply -f "https://github.com/cert-manager/cert-manager/releases/download/${CERT_MANAGER_VERSION}/cert-manager.yaml"

echo "==> Waiting for cert-manager pods to be ready (timeout ${CERT_MANAGER_DEPLOYMENT_WAIT_TIMEOUT})..."
kubectl wait --for=condition=Available deployment --all -n cert-manager --timeout="${CERT_MANAGER_DEPLOYMENT_WAIT_TIMEOUT}"

echo "==> Installing Cluster API core providers + CAAPH (addon helm)..."
if kubectl get deployment capi-controller-manager -n capi-system >/dev/null 2>&1 && \
   kubectl get deployment capi-kubeadm-bootstrap-controller-manager -n capi-kubeadm-bootstrap-system >/dev/null 2>&1 && \
   kubectl get deployment capi-kubeadm-control-plane-controller-manager -n capi-kubeadm-control-plane-system >/dev/null 2>&1; then
  echo "    Cluster API core providers already installed."
  # Install CAAPH if not already present.
  if ! kubectl get crd helmchartproxies.addons.cluster.x-k8s.io >/dev/null 2>&1; then
    echo "    Installing CAAPH (Cluster API Addon Provider for Helm)..."
    clusterctl init --addon helm
  else
    echo "    CAAPH already installed, skipping."
  fi
else
  clusterctl init \
    --core "cluster-api:${CAPI_PROVIDER_VERSION}" \
    --bootstrap "kubeadm:${CAPI_PROVIDER_VERSION}" \
    --control-plane "kubeadm:${CAPI_PROVIDER_VERSION}" \
    --addon helm
fi

echo "==> Waiting for Cluster API core providers + CAAPH to be ready (timeout ${CAPI_DEPLOYMENT_WAIT_TIMEOUT})..."
capi_wait_failed=0
kubectl wait --for=condition=Available deployment --all -n capi-system --timeout="${CAPI_DEPLOYMENT_WAIT_TIMEOUT}" || capi_wait_failed=1
kubectl wait --for=condition=Available deployment --all -n capi-kubeadm-bootstrap-system --timeout="${CAPI_DEPLOYMENT_WAIT_TIMEOUT}" || capi_wait_failed=1
kubectl wait --for=condition=Available deployment --all -n capi-kubeadm-control-plane-system --timeout="${CAPI_DEPLOYMENT_WAIT_TIMEOUT}" || capi_wait_failed=1
kubectl wait --for=condition=Available deployment --all -n caaph-system --timeout="${CAPI_DEPLOYMENT_WAIT_TIMEOUT}" || capi_wait_failed=1
if [ "${capi_wait_failed}" -ne 0 ]; then
  echo "ERROR: CAPI/CAAPH deployments did not become Available in time." >&2
  echo "    Check: kubectl get pods -A | grep -E 'capi-|caaph-'" >&2
  echo "    Increase wait with: export CAPI_DEPLOYMENT_WAIT_TIMEOUT=1200s" >&2
  exit 1
fi

# Inject corporate CA into CAPI core controllers so clustercache can connect
# to workload cluster apiservers behind TLS inspection.
inject_corp_ca_into_capi_controllers

echo "==> Building and loading CAPALI controller image..."
cd "${REPO_ROOT}"
make docker-build TAG=dev
kind load docker-image "docker.io/webbertao/cluster-api-alicloud-controller:dev" --name "${KIND_CLUSTER_NAME}"

echo "==> Deploying CAPALI controller..."
make deploy TAG=dev

# AliCloudClusterControllerIdentity "default" is auto-created by
# AutoControllerIdentityCreator when an AliCloudCluster needs it (direct identityRef
# or AliCloudClusterRoleIdentity with sourceIdentityRef → default). See exp/controlleridentitycreator/.

echo "==> Waiting for CAPALI controller to be ready..."
kubectl wait --for=condition=Available deployment --all -n capali-system --timeout="${CAPALI_DEPLOYMENT_WAIT_TIMEOUT}"

# Inject corporate CA into CAPALI controller (deployed after CAPI core providers).
inject_corp_ca_into_capi_controllers

echo "==> AliCloud manager credentials (capali-manager-credentials)..."
if [ -n "${ALIBABA_CLOUD_ACCESS_KEY_ID:-}" ] && [ -n "${ALIBABA_CLOUD_ACCESS_KEY_SECRET:-}" ]; then
  kubectl create secret generic capali-manager-credentials \
    -n capali-system \
    --from-literal=accessKeyID="${ALIBABA_CLOUD_ACCESS_KEY_ID}" \
    --from-literal=accessKeySecret="${ALIBABA_CLOUD_ACCESS_KEY_SECRET}" \
    --dry-run=client -o yaml | kubectl apply -f -
  kubectl rollout restart deployment/capali-controller-manager -n capali-system
  kubectl rollout status deployment/capali-controller-manager -n capali-system --timeout=180s
  echo "    Applied capali-manager-credentials and restarted capali-controller-manager."
else
  echo "    Skipped: set ALIBABA_CLOUD_ACCESS_KEY_ID and ALIBABA_CLOUD_ACCESS_KEY_SECRET to create the secret automatically."
  echo "    Or create it manually, then restart the controller if the pod started without credentials:"
  echo "      kubectl create secret generic capali-manager-credentials -n capali-system \\"
  echo "        --from-literal=accessKeyID=\"\${ALIBABA_CLOUD_ACCESS_KEY_ID}\" \\"
  echo "        --from-literal=accessKeySecret=\"\${ALIBABA_CLOUD_ACCESS_KEY_SECRET}\""
  echo "      kubectl rollout restart deployment/capali-controller-manager -n capali-system"
fi

echo "==> Kind cluster '${KIND_CLUSTER_NAME}' is ready with CAPALI + CAAPH deployed."
echo "    Use 'kubectl get pods -n capali-system' and 'kubectl get pods -n caaph-system' to verify."
