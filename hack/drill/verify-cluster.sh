#!/usr/bin/env bash
set -euo pipefail

NAMESPACE="${NAMESPACE:-default}"
CLUSTER_NAME="${CLUSTER_NAME:-test-cluster}"
TIMEOUT="${TIMEOUT:-300}"

echo "==> Verifying AliCloudCluster resource readiness..."

echo "--- Checking CAPALI controller status ---"
kubectl get pods -n capali-system
echo

echo "--- Checking CRDs ---"
kubectl get crds | grep -i alicloud || echo "WARNING: No AliCloud CRDs found"
echo

echo "--- Checking AliCloudCluster resources ---"
if kubectl get alicloudcluster -n "${NAMESPACE}" "${CLUSTER_NAME}" &>/dev/null; then
  echo "AliCloudCluster '${CLUSTER_NAME}' found in namespace '${NAMESPACE}'."
  kubectl get alicloudcluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o wide
  echo

  echo "--- AliCloudCluster status ---"
  kubectl get alicloudcluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o jsonpath='{.status}' | python3 -m json.tool 2>/dev/null || \
    kubectl get alicloudcluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o jsonpath='{.status}'
  echo

  READY=$(kubectl get alicloudcluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o jsonpath='{.status.ready}' 2>/dev/null || echo "false")
  if [ "${READY}" = "true" ]; then
    echo "AliCloudCluster '${CLUSTER_NAME}' is READY."
  else
    echo "AliCloudCluster '${CLUSTER_NAME}' is NOT ready yet. Status: ready=${READY}"
  fi
else
  echo "No AliCloudCluster '${CLUSTER_NAME}' found in namespace '${NAMESPACE}'."
  echo
  echo "Available AliCloudCluster resources:"
  kubectl get alicloudcluster --all-namespaces 2>/dev/null || echo "  (none found)"
fi

echo
echo "--- Checking AliCloudMachine resources ---"
kubectl get alicloudmachine --all-namespaces 2>/dev/null || echo "  No AliCloudMachine resources found."

echo
echo "--- Checking Cluster API resources ---"
kubectl get clusters --all-namespaces 2>/dev/null || echo "  No Cluster resources found."

echo
echo "==> Verification complete."
