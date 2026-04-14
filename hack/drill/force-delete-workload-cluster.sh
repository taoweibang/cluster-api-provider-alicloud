#!/usr/bin/env bash
# Force-remove workload cluster CRs from the management cluster when normal delete is stuck
# (e.g. AliCloud delete fails on NAT/SG/VPC and finalizers never clear).
# WARNING: Kubernetes objects are removed immediately; cloud resources (VPC/NAT/ECS/SLB/EIP)
# may still exist — clean them in Alibaba Cloud console or fix the controller and re-reconcile.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

NAMESPACE="${NAMESPACE:-default}"
CLUSTER_NAME="${CLUSTER_NAME:-drill-byo-cluster}"
CLUSTER_LABEL="cluster.x-k8s.io/cluster-name=${CLUSTER_NAME}"
KCP_NAME="${CLUSTER_NAME}-control-plane"
MD_NAME="${CLUSTER_NAME}-md-0"

require_command() {
  if ! command -v "${1}" >/dev/null 2>&1; then
    echo "ERROR: required command not found: ${1}" >&2
    exit 1
  fi
}

require_command kubectl

echo "==> Force-delete workload cluster '${CLUSTER_NAME}' in namespace '${NAMESPACE}'"
echo "    (clears finalizers; cloud resources may remain)"

strip_finalizers() {
  local kind="$1"
  local name="$2"
  if kubectl get "${kind}" "${name}" -n "${NAMESPACE}" >/dev/null 2>&1; then
    echo "    stripping finalizers: ${kind}/${name}"
    kubectl patch "${kind}" "${name}" -n "${NAMESPACE}" --type=merge -p '{"metadata":{"finalizers":[]}}' 2>/dev/null || true
  fi
}

# Infra cluster often blocks everything when cloud teardown fails
strip_finalizers "alicloudcluster" "${CLUSTER_NAME}"
strip_finalizers "cluster" "${CLUSTER_NAME}"

# Any remaining CAPI / CAPALI objects (stuck machines, KCP, MD, templates)
strip_finalizers "kubeadmcontrolplane" "${KCP_NAME}"
strip_finalizers "machinedeployment" "${MD_NAME}"

while read -r name; do
  [ -z "${name}" ] && continue
  strip_finalizers "machine" "${name}"
done < <(kubectl get machine -n "${NAMESPACE}" -l "${CLUSTER_LABEL}" -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' 2>/dev/null || true)

while read -r name; do
  [ -z "${name}" ] && continue
  strip_finalizers "alicloudmachine" "${name}"
done < <(kubectl get alicloudmachine -n "${NAMESPACE}" -l "${CLUSTER_LABEL}" -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' 2>/dev/null || true)

# MachineSets have generated names — strip by label only
while read -r name; do
  [ -z "${name}" ] && continue
  strip_finalizers "machineset" "${name}"
done < <(kubectl get machineset -n "${NAMESPACE}" -l "${CLUSTER_LABEL}" -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' 2>/dev/null || true)

strip_finalizers "alicloudmachinetemplate" "${KCP_NAME}"
strip_finalizers "alicloudmachinetemplate" "${MD_NAME}"
strip_finalizers "kubeadmconfigtemplate" "${MD_NAME}"

echo "--- Remaining (expect empty) ---"
kubectl get cluster,alicloudcluster,kubeadmcontrolplane,machinedeployment,machine,alicloudmachine \
  -n "${NAMESPACE}" 2>/dev/null | grep -E "${CLUSTER_NAME}|^NAME" || echo "    (none)"
echo "==> Done. Verify Alibaba Cloud for orphaned VPC/NAT/EIP/ECS if delete failed in-controller."
