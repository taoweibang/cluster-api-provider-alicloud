#!/usr/bin/env bash
# create-ram-role.sh — thin wrapper around `clusteralicloudadm bootstrap ram`.
#
# Builds the clusteralicloudadm Go binary if it is not already in bin/ and
# then delegates to it.  This avoids requiring the `aliyun` CLI.
#
# Usage:
#   CLUSTER_NAME=my-cluster ./hack/drill/create-ram-role.sh [create|delete]
#
# The default action is "create".  Pass "delete" to remove roles.
#
# Override role names:
#   CONTROL_PLANE_ROLE_NAME=my-cp-role NODE_ROLE_NAME=my-node-role ./hack/drill/create-ram-role.sh
#
# Credentials are read from the environment (no arguments needed if env is set):
#   ALIBABA_CLOUD_ACCESS_KEY_ID / ALIBABA_CLOUD_ACCESS_KEY_SECRET
#   or ALIBABA_CLOUD_ACCESS_KEY_ID / ALIBABA_CLOUD_ACCESS_KEY_SECRET
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
BIN="${REPO_ROOT}/bin/clusteralicloudadm"

CLUSTER_NAME="${CLUSTER_NAME:-drill-workload-cluster}"
ACTION="${1:-create}"

# Build the binary if missing.
if [ ! -x "${BIN}" ]; then
  echo "==> Building clusteralicloudadm..."
  cd "${REPO_ROOT}"
  GOPROXY="${GOPROXY:-https://proxy.golang.org}" \
    go build -o "${BIN}" ./cmd/clusteralicloudadm
  echo "    Built: ${BIN}"
fi

# Build flags.
FLAGS=(--cluster-name "${CLUSTER_NAME}")
if [ -n "${CONTROL_PLANE_ROLE_NAME:-}" ]; then
  FLAGS+=(--control-plane-role-name "${CONTROL_PLANE_ROLE_NAME}")
fi
if [ -n "${NODE_ROLE_NAME:-}" ]; then
  FLAGS+=(--node-role-name "${NODE_ROLE_NAME}")
fi

case "${ACTION}" in
  create)
    exec "${BIN}" bootstrap ram create-roles "${FLAGS[@]}"
    ;;
  delete)
    exec "${BIN}" bootstrap ram delete-roles --yes "${FLAGS[@]}"
    ;;
  *)
    echo "ERROR: unknown action '${ACTION}'. Use 'create' or 'delete'." >&2
    exit 1
    ;;
esac
