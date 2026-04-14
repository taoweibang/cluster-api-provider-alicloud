#!/usr/bin/env bash
# deploy-workload-cluster-argocd.sh — Deploy a self-managed workload cluster
# using CAAPH (HelmChartProxy) for Cilium CNI + ArgoCD App of Apps pattern,
# and ClusterResourceSet for CCM (Alibaba Cloud CCM has no official Helm
# chart yet).
#
# This is the ArgoCD variant of deploy-workload-cluster.sh. Key differences:
#   - Cilium CNI installed via CAAPH HelmChartProxy (official Helm chart).
#   - ArgoCD installed via CAAPH HelmChartProxy for Day-2 GitOps management.
#   - App of Apps pattern via CAAPH argocd-apps chart deploying:
#       - kube-prometheus-stack (monitoring)
#       - ingress-nginx (ingress controller)
#       - alibaba-cloud-csi-driver (persistent volumes)
#   - CCM still uses ClusterResourceSet (no official Helm chart available).
#
# For e2e testing, see: make test-e2e-argocd
#
# Prerequisites:
#   1. Management cluster with CAPALI + CAPI + cert-manager (see create-kind-cluster.sh).
#   2. CAAPH (Cluster API Addon Provider for Helm) installed:
#        clusterctl init --addon helm
#      Or if CAPI is already initialized:
#        clusterctl init --addon helm --bootstrap - --control-plane - --core -
#   3. CAPALI_ASSUME_ROLE_ARN set for AssumeRole identity.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
TEMPLATE_PATH="${TEMPLATE_PATH:-${REPO_ROOT}/templates/cluster-template-roleidentity-argocd.yaml}"

NAMESPACE="${NAMESPACE:-default}"
CLUSTER_NAME="${CLUSTER_NAME:-drill-argocd-cluster}"
ALICLOUD_REGION="${ALICLOUD_REGION:-us-east-1}"
ALICLOUD_SSH_KEY_NAME="${ALICLOUD_SSH_KEY_NAME:-capali-ssh}"
KUBERNETES_VERSION="${KUBERNETES_VERSION:-v1.34.3}"
CONTROL_PLANE_MACHINE_COUNT="${CONTROL_PLANE_MACHINE_COUNT:-1}"
WORKER_MACHINE_COUNT="${WORKER_MACHINE_COUNT:-1}"
ALICLOUD_CONTROL_PLANE_MACHINE_TYPE="${ALICLOUD_CONTROL_PLANE_MACHINE_TYPE:-ecs.c9i.xlarge}"
ALICLOUD_NODE_MACHINE_TYPE="${ALICLOUD_NODE_MACHINE_TYPE:-ecs.c9i.xlarge}"
ALICLOUD_IMAGE_ID="${ALICLOUD_IMAGE_ID:-ubuntu_24_04_x64_20G_alibase_20260213.vhd}"

ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME="${ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME:-${CLUSTER_NAME}-control-plane}"
ALICLOUD_NODE_RAM_ROLE_NAME="${ALICLOUD_NODE_RAM_ROLE_NAME:-${CLUSTER_NAME}-nodes}"

CAPALI_ASSUME_ROLE_ARN="${CAPALI_ASSUME_ROLE_ARN:-}"
CAPALI_PRE_KUBEADM_SLB_WAIT_SECONDS="${CAPALI_PRE_KUBEADM_SLB_WAIT_SECONDS:-120}"

WATCH_INTERVAL_SECONDS="${WATCH_INTERVAL_SECONDS:-30}"
WATCH_TIMEOUT_SECONDS="${WATCH_TIMEOUT_SECONDS:-3600}"

K8S_SEMVER="${KUBERNETES_VERSION#v}"
K8S_MINOR="v${K8S_SEMVER%.*}"

# shellcheck source=hack/drill/corp-ca.sh
source "${SCRIPT_DIR}/corp-ca.sh"

if [ -f "${SCRIPT_DIR}/corp-ca.env" ]; then
  # shellcheck source=/dev/null
  source "${SCRIPT_DIR}/corp-ca.env"
fi

if [ -n "${KIND_CORP_CA_BUNDLE:-}" ] && [ -z "${CORP_CA_BUNDLE:-}" ]; then
  export CORP_CA_BUNDLE="${KIND_CORP_CA_BUNDLE}"
fi

DRY_RUN=0
WATCH_AFTER_APPLY=0
WATCH_ONLY=0
for arg in "$@"; do
  case "${arg}" in
  --dry-run) DRY_RUN=1 ;;
  --watch) WATCH_AFTER_APPLY=1 ;;
  --watch-only) WATCH_ONLY=1 ;;
  --help|-h)
    cat <<USAGE
Usage: $0 [--dry-run] [--watch] [--watch-only]

  --dry-run     Render + client dry-run only (no kubectl apply).
  --watch       After kubectl apply, poll until Cluster is Ready (or timeout).
  --watch-only  Skip apply; only poll an existing Cluster.

This script deploys a self-managed workload cluster using:
  - CAAPH HelmChartProxy for Cilium CNI (eBPF-based networking)
  - CAAPH HelmChartProxy for ArgoCD (Day-2 GitOps management)
  - CAAPH HelmChartProxy for ArgoCD Apps (App of Apps pattern):
      - kube-prometheus-stack (monitoring/alerting)
      - ingress-nginx (ingress controller)
      - alibaba-cloud-csi-driver (persistent volumes)
  - ClusterResourceSet for Alibaba Cloud CCM (no Helm chart available)
  - AliCloudClusterRoleIdentity for STS AssumeRole

Prerequisites:
  1. CAAPH must be installed: clusterctl init --addon helm
  2. CAPALI_ASSUME_ROLE_ARN must be set.

Environment variables:
  CLUSTER_NAME                       (default: drill-argocd-cluster)
  ALICLOUD_REGION                    (default: us-east-1)
  KUBERNETES_VERSION                 (default: v1.34.3)
  ALICLOUD_IMAGE_ID                  (default: ubuntu_24_04_x64...)
  ALICLOUD_SSH_KEY_NAME              (default: capali-ssh)
  CONTROL_PLANE_MACHINE_COUNT        (default: 1)
  WORKER_MACHINE_COUNT               (default: 1)
  CAPALI_ASSUME_ROLE_ARN             RAM role ARN for AssumeRole identity (REQUIRED)
  ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME  (default: <cluster-name>-control-plane)
  ALICLOUD_NODE_RAM_ROLE_NAME        (default: <cluster-name>-nodes)

After deployment, access ArgoCD on the workload cluster:
  kubectl --kubeconfig=/tmp/\${CLUSTER_NAME}.kubeconfig get secret argocd-initial-admin-secret \\
    -n argocd -o jsonpath='{.data.password}' | base64 -d
  kubectl --kubeconfig=/tmp/\${CLUSTER_NAME}.kubeconfig port-forward svc/argocd-server -n argocd 8080:80
USAGE
    exit 0
    ;;
  *)
    echo "ERROR: unknown argument: ${arg}" >&2
    echo "Try: $0 --help" >&2
    exit 1
    ;;
  esac
done

export CLUSTER_NAME NAMESPACE ALICLOUD_REGION KUBERNETES_VERSION K8S_SEMVER K8S_MINOR
export ALICLOUD_SSH_KEY_NAME ALICLOUD_IMAGE_ID
export ALICLOUD_CONTROL_PLANE_MACHINE_TYPE ALICLOUD_NODE_MACHINE_TYPE
export CONTROL_PLANE_MACHINE_COUNT WORKER_MACHINE_COUNT
export ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME ALICLOUD_NODE_RAM_ROLE_NAME
export CAPALI_ASSUME_ROLE_ARN CAPALI_PRE_KUBEADM_SLB_WAIT_SECONDS

require_command() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "ERROR: required command not found: $1" >&2
    exit 1
  fi
}

require_env() {
  if [ -z "${!1:-}" ]; then
    echo "ERROR: required environment variable is not set: $1" >&2
    exit 1
  fi
}

watch_cluster() {
  local deadline=$(( $(date +%s) + WATCH_TIMEOUT_SECONDS ))
  local jp_ready='{.status.conditions[?(@.type=="Available")].status}'
  local kubeconfig_patched=0

  echo "==> Watching cluster '${CLUSTER_NAME}' in namespace '${NAMESPACE}'..."
  echo "    interval=${WATCH_INTERVAL_SECONDS}s, timeout=${WATCH_TIMEOUT_SECONDS}s"

  while [ "$(date +%s)" -lt "${deadline}" ]; do
    echo "--- $(date -Iseconds) ---"
    kubectl get cluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o wide 2>/dev/null || true
    kubectl get machines -n "${NAMESPACE}" -l "cluster.x-k8s.io/cluster-name=${CLUSTER_NAME}" -o wide 2>/dev/null || true

    # Patch kubeconfig with corporate CA if needed.
    if [ "${kubeconfig_patched}" -eq 0 ]; then
      if kubectl get secret -n "${NAMESPACE}" "${CLUSTER_NAME}-kubeconfig" &>/dev/null; then
        patch_kubeconfig_corp_ca "${NAMESPACE}" "${CLUSTER_NAME}-kubeconfig" && kubeconfig_patched=1
      fi
    fi

    # Check HelmChartProxy / HelmReleaseProxy status.
    echo "    CAAPH HelmReleaseProxy status:"
    kubectl get helmreleaseproxy -n "${NAMESPACE}" \
      -l "cluster.x-k8s.io/cluster-name=${CLUSTER_NAME}" -o wide 2>/dev/null || echo "    (none yet)"

    local ready
    ready=$(kubectl get cluster -n "${NAMESPACE}" "${CLUSTER_NAME}" \
      -o "jsonpath=${jp_ready}" 2>/dev/null || echo "")
    if [ "${ready}" = "True" ]; then
      echo "==> Cluster '${CLUSTER_NAME}' reports Available=True."
      echo ""
      echo "==> Retrieve kubeconfig:"
      echo "    kubectl get secret -n ${NAMESPACE} ${CLUSTER_NAME}-kubeconfig -o jsonpath='{.data.value}' | base64 -d > /tmp/${CLUSTER_NAME}.kubeconfig"
      echo ""
      echo "==> Access ArgoCD (after kubeconfig is saved):"
      echo "    kubectl --kubeconfig=/tmp/${CLUSTER_NAME}.kubeconfig get secret argocd-initial-admin-secret -n argocd -o jsonpath='{.data.password}' | base64 -d"
      echo "    kubectl --kubeconfig=/tmp/${CLUSTER_NAME}.kubeconfig port-forward svc/argocd-server -n argocd 8080:80"
      echo ""
      echo "==> Check App of Apps status:"
      echo "    kubectl --kubeconfig=/tmp/${CLUSTER_NAME}.kubeconfig get applications -n argocd"
      return 0
    fi

    sleep "${WATCH_INTERVAL_SECONDS}"
  done

  echo "ERROR: watch timed out after ${WATCH_TIMEOUT_SECONDS}s." >&2
  return 1
}

require_command kubectl

if [ "${WATCH_ONLY}" -eq 1 ]; then
  watch_cluster
  exit $?
fi

require_command clusterctl
require_env CAPALI_ASSUME_ROLE_ARN

if [ ! -f "${TEMPLATE_PATH}" ]; then
  echo "ERROR: template not found: ${TEMPLATE_PATH}" >&2
  exit 1
fi

if [ "${DRY_RUN}" -eq 0 ]; then
  echo "==> Validating management cluster prerequisites..."
  kubectl get deployment capi-controller-manager -n capi-system >/dev/null
  kubectl get deployment capali-controller-manager -n capali-system >/dev/null

  # Verify CAAPH is installed.
  if ! kubectl get crd helmchartproxies.addons.cluster.x-k8s.io &>/dev/null; then
    echo "ERROR: HelmChartProxy CRD not found. CAAPH is not installed." >&2
    echo "       Install it: clusterctl init --addon helm --bootstrap - --control-plane - --core -" >&2
    exit 1
  fi

  echo "==> Ensuring namespace '${NAMESPACE}' exists..."
  kubectl create namespace "${NAMESPACE}" --dry-run=client -o yaml | kubectl apply -f -
fi

echo "==> Generating workload cluster manifest (ArgoCD variant)..."
echo "    CLUSTER_NAME=${CLUSTER_NAME}"
echo "    ALICLOUD_REGION=${ALICLOUD_REGION}"
echo "    KUBERNETES_VERSION=${KUBERNETES_VERSION}"
echo "    CAPALI_ASSUME_ROLE_ARN=${CAPALI_ASSUME_ROLE_ARN}"
echo "    TEMPLATE_PATH=${TEMPLATE_PATH}"
echo "    Addons: Cilium (CAAPH Helm), ArgoCD (CAAPH Helm), ArgoCD Apps (CAAPH Helm), CCM (ClusterResourceSet)"

if [ "${DRY_RUN}" -eq 1 ]; then
  clusterctl generate cluster "${CLUSTER_NAME}" \
    --target-namespace "${NAMESPACE}" \
    --kubernetes-version "${KUBERNETES_VERSION}" \
    --control-plane-machine-count "${CONTROL_PLANE_MACHINE_COUNT}" \
    --worker-machine-count "${WORKER_MACHINE_COUNT}" \
    --from "${TEMPLATE_PATH}"
  echo ""
  echo "==> Dry-run complete (output above). Nothing applied."
  exit 0
fi

clusterctl generate cluster "${CLUSTER_NAME}" \
  --target-namespace "${NAMESPACE}" \
  --kubernetes-version "${KUBERNETES_VERSION}" \
  --control-plane-machine-count "${CONTROL_PLANE_MACHINE_COUNT}" \
  --worker-machine-count "${WORKER_MACHINE_COUNT}" \
  --from "${TEMPLATE_PATH}" | kubectl apply -f -

echo "==> Workload cluster manifest applied."
echo ""
echo "--- Cluster ---"
kubectl get cluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o wide 2>/dev/null || true
echo ""
echo "--- HelmChartProxy resources ---"
kubectl get helmchartproxy 2>/dev/null || true
echo ""

if [ "${WATCH_AFTER_APPLY}" -eq 1 ]; then
  watch_cluster
fi

echo "==> Next steps:"
echo "    Watch:  NAMESPACE=${NAMESPACE} CLUSTER_NAME=${CLUSTER_NAME} $0 --watch-only"
echo "    Kubeconfig: kubectl get secret -n ${NAMESPACE} ${CLUSTER_NAME}-kubeconfig -o jsonpath='{.data.value}' | base64 -d"
echo "    Delete: kubectl delete cluster -n ${NAMESPACE} ${CLUSTER_NAME}"
