#!/usr/bin/env bash
# Remove workload cluster objects created by deploy-workload-cluster.sh (same template naming).
# Does not undeploy CAPALI, delete Kind, or remove cloud resources (VPC/ECS) — only management-cluster CRs.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
TEMPLATE_PATH="${TEMPLATE_PATH:-${REPO_ROOT}/templates/cluster-template.yaml}"

NAMESPACE="${NAMESPACE:-default}"
CLUSTER_NAME="${CLUSTER_NAME:-drill-byo-cluster}"
ALICLOUD_REGION="${ALICLOUD_REGION:-}"
ALICLOUD_SSH_KEY_NAME="${ALICLOUD_SSH_KEY_NAME:-}"
KUBERNETES_VERSION="${KUBERNETES_VERSION:-v1.30.0}"
CONTROL_PLANE_MACHINE_COUNT="${CONTROL_PLANE_MACHINE_COUNT:-1}"
WORKER_MACHINE_COUNT="${WORKER_MACHINE_COUNT:-1}"
ALICLOUD_CONTROL_PLANE_MACHINE_TYPE="${ALICLOUD_CONTROL_PLANE_MACHINE_TYPE:-ecs.g7.xlarge}"
ALICLOUD_NODE_MACHINE_TYPE="${ALICLOUD_NODE_MACHINE_TYPE:-ecs.g7.xlarge}"

# kubectl delete --timeout (1.18+); increase if cloud finalizers are slow.
CLUSTER_DELETE_TIMEOUT="${CLUSTER_DELETE_TIMEOUT:-600s}"
ORPHAN_DELETE_TIMEOUT="${ORPHAN_DELETE_TIMEOUT:-300s}"

DRY_RUN=0
if [ "${1:-}" = "--dry-run" ]; then
  DRY_RUN=1
fi

export CLUSTER_NAME NAMESPACE ALICLOUD_REGION ALICLOUD_SSH_KEY_NAME KUBERNETES_VERSION
export CONTROL_PLANE_MACHINE_COUNT WORKER_MACHINE_COUNT
export ALICLOUD_CONTROL_PLANE_MACHINE_TYPE ALICLOUD_NODE_MACHINE_TYPE

require_command() {
  local cmd="$1"
  if ! command -v "${cmd}" >/dev/null 2>&1; then
    echo "ERROR: required command not found: ${cmd}" >&2
    exit 1
  fi
}

require_command kubectl

if [ "${DRY_RUN}" -eq 1 ]; then
  require_command clusterctl
  if [ ! -f "${TEMPLATE_PATH}" ]; then
    echo "ERROR: cluster template not found: ${TEMPLATE_PATH}" >&2
    exit 1
  fi
fi

KCP_NAME="${CLUSTER_NAME}-control-plane"
MD_NAME="${CLUSTER_NAME}-md-0"
CLUSTER_LABEL="cluster.x-k8s.io/cluster-name=${CLUSTER_NAME}"

delete_args=(--ignore-not-found)
if [ "${DRY_RUN}" -eq 1 ]; then
  delete_args+=(--dry-run=client)
fi

if [ "${DRY_RUN}" -eq 1 ]; then
  require_env() {
    local name="$1"
    if [ -z "${!name:-}" ]; then
      echo "ERROR: required environment variable is not set: ${name}" >&2
      echo "    Dry-run uses clusterctl generate; set the same vars as deploy-workload-cluster.sh." >&2
      exit 1
    fi
  }
  require_env ALICLOUD_REGION
  require_env ALICLOUD_SSH_KEY_NAME

  echo "==> Dry-run: would delete resources matching deploy-workload-cluster template..."
  tmp_yaml="$(mktemp)"
  trap 'rm -f "${tmp_yaml}"' EXIT
  clusterctl generate cluster "${CLUSTER_NAME}" \
    --target-namespace "${NAMESPACE}" \
    --kubernetes-version "${KUBERNETES_VERSION}" \
    --control-plane-machine-count "${CONTROL_PLANE_MACHINE_COUNT}" \
    --worker-machine-count "${WORKER_MACHINE_COUNT}" \
    --from "${TEMPLATE_PATH}" > "${tmp_yaml}"
  if ! [ -s "${tmp_yaml}" ]; then
    echo "ERROR: clusterctl produced an empty manifest." >&2
    exit 1
  fi
  kubectl delete "${delete_args[@]}" -f "${tmp_yaml}"
  echo "==> Dry-run OK."
  exit 0
fi

echo "==> Deleting workload cluster '${CLUSTER_NAME}' in namespace '${NAMESPACE}'..."

echo "--- Delete Cluster (CAPI reconciles child objects) ---"
kubectl delete cluster "${CLUSTER_NAME}" -n "${NAMESPACE}" "${delete_args[@]}" --wait=true --timeout="${CLUSTER_DELETE_TIMEOUT}" || true

echo "--- Delete remaining CAPI / control-plane objects (if any) ---"
kubectl delete kubeadmcontrolplane "${KCP_NAME}" -n "${NAMESPACE}" "${delete_args[@]}" --wait=true --timeout="${ORPHAN_DELETE_TIMEOUT}" || true
kubectl delete machinedeployment "${MD_NAME}" -n "${NAMESPACE}" "${delete_args[@]}" --wait=true --timeout="${ORPHAN_DELETE_TIMEOUT}" || true
kubectl delete machineset -n "${NAMESPACE}" -l "${CLUSTER_LABEL}" "${delete_args[@]}" --wait=true --timeout="${ORPHAN_DELETE_TIMEOUT}" || true
kubectl delete machine -n "${NAMESPACE}" -l "${CLUSTER_LABEL}" "${delete_args[@]}" --wait=true --timeout="${ORPHAN_DELETE_TIMEOUT}" || true

echo "--- Delete CAPALI machine objects (if any) ---"
kubectl delete alicloudmachine -n "${NAMESPACE}" -l "${CLUSTER_LABEL}" "${delete_args[@]}" --wait=true --timeout="${ORPHAN_DELETE_TIMEOUT}" || true

echo "--- Delete AliCloudCluster ---"
kubectl delete alicloudcluster "${CLUSTER_NAME}" -n "${NAMESPACE}" "${delete_args[@]}" --wait=true --timeout="${ORPHAN_DELETE_TIMEOUT}" || true

echo "--- Delete templates (not always owner-deleted with Cluster) ---"
kubectl delete alicloudmachinetemplate "${KCP_NAME}" "${MD_NAME}" -n "${NAMESPACE}" "${delete_args[@]}" --wait=true --timeout=120s || true
kubectl delete kubeadmconfigtemplate "${MD_NAME}" -n "${NAMESPACE}" "${delete_args[@]}" --wait=true --timeout=120s || true

echo
echo "==> Spot check (expect NotFound / no rows if fully removed): ---"
kubectl get cluster "${CLUSTER_NAME}" -n "${NAMESPACE}" 2>/dev/null || true
kubectl get alicloudcluster "${CLUSTER_NAME}" -n "${NAMESPACE}" 2>/dev/null || true
kubectl get kubeadmcontrolplane "${KCP_NAME}" -n "${NAMESPACE}" 2>/dev/null || true
kubectl get machinedeployment "${MD_NAME}" -n "${NAMESPACE}" 2>/dev/null || true

echo
echo "==> Done. Cloud resources (VPC/ECS/SLB) are released only after controllers finish deletion;"
echo "    check Alibaba Cloud console if costs persist."
