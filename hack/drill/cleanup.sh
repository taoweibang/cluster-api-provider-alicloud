#!/usr/bin/env bash
set -euo pipefail

KIND_CLUSTER_NAME="${KIND_CLUSTER_NAME:-capali-test}"
NAMESPACE="${NAMESPACE:-default}"

echo "==> Cleaning up test resources..."

echo "--- Deleting AliCloudCluster resources ---"
kubectl delete alicloudcluster --all -n "${NAMESPACE}" --ignore-not-found --timeout=60s 2>/dev/null || true

echo "--- Deleting AliCloudMachine resources ---"
kubectl delete alicloudmachine --all -n "${NAMESPACE}" --ignore-not-found --timeout=60s 2>/dev/null || true

echo "--- Deleting AliCloudMachineTemplate resources ---"
kubectl delete alicloudmachinetemplate --all -n "${NAMESPACE}" --ignore-not-found --timeout=60s 2>/dev/null || true

echo "--- Deleting Cluster resources ---"
kubectl delete cluster --all -n "${NAMESPACE}" --ignore-not-found --timeout=120s 2>/dev/null || true

echo "--- Deleting MachineDeployment resources ---"
kubectl delete machinedeployment --all -n "${NAMESPACE}" --ignore-not-found --timeout=60s 2>/dev/null || true

echo "--- Undeploying CAPALI controller ---"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
cd "${REPO_ROOT}"
make undeploy 2>/dev/null || true

echo "--- Deleting Kind cluster '${KIND_CLUSTER_NAME}' ---"
kind delete cluster --name "${KIND_CLUSTER_NAME}" 2>/dev/null || true

echo "==> Verifying cleanup..."
if kind get clusters 2>/dev/null | grep -q "^${KIND_CLUSTER_NAME}$"; then
  echo "WARNING: Kind cluster '${KIND_CLUSTER_NAME}' still exists."
else
  echo "Kind cluster '${KIND_CLUSTER_NAME}' has been deleted."
fi

echo "==> Cleanup complete."
