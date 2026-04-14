#!/usr/bin/env bash
# deploy-workload-cluster-byo.sh — thin wrapper around deploy-workload-cluster.sh
# that sources hack/drill/byo-infra.env and points clusterctl at the BYO template.
#
# Prerequisites:
#   1. Run hack/drill/provision-byo-infra.sh to create the VPC, VSwitches, and
#      NAT Gateway.  It writes hack/drill/byo-infra.env with all resource IDs.
#   2. Ensure the management cluster (Kind) is up and the CAPALI controller is
#      running (hack/drill/create-kind-cluster.sh).
#
# Usage:
#   CLUSTER_NAME=drill-byo ALICLOUD_REGION=cn-hangzhou \
#     ./hack/drill/deploy-workload-cluster-byo.sh [--watch] [--dry-run]
#
# All flags (--watch, --dry-run, --watch-only) are forwarded verbatim to
# deploy-workload-cluster.sh.
#
# Variables in byo-infra.env take effect automatically; individual vars can be
# overridden in the shell before invoking this script.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
ENV_FILE="${SCRIPT_DIR}/byo-infra.env"

# ---------------------------------------------------------------------------
# Source byo-infra.env
# ---------------------------------------------------------------------------

if [ ! -f "${ENV_FILE}" ]; then
  echo "ERROR: ${ENV_FILE} not found." >&2
  echo "       Run hack/drill/provision-byo-infra.sh first to create BYO infrastructure." >&2
  exit 1
fi

# shellcheck source=/dev/null
source "${ENV_FILE}"
echo "==> Loaded BYO infrastructure IDs from ${ENV_FILE}."

# ---------------------------------------------------------------------------
# Validate required BYO variables
# ---------------------------------------------------------------------------

for var in ALICLOUD_VPC_ID ALICLOUD_VPC_CIDR \
           ALICLOUD_VSWITCH_PRIVATE_A_ID ALICLOUD_VSWITCH_PRIVATE_A_CIDR \
           ALICLOUD_VSWITCH_PUBLIC_A_ID  ALICLOUD_VSWITCH_PUBLIC_A_CIDR \
           ALICLOUD_ZONE_A; do
  if [ -z "${!var:-}" ]; then
    echo "ERROR: ${var} is not set (should be present in ${ENV_FILE})." >&2
    exit 1
  fi
done

echo "    VPC:             ${ALICLOUD_VPC_ID}  (${ALICLOUD_VPC_CIDR})"
echo "    Private VSwitch: ${ALICLOUD_VSWITCH_PRIVATE_A_ID}  (${ALICLOUD_VSWITCH_PRIVATE_A_CIDR}, zone ${ALICLOUD_ZONE_A})"
echo "    Public VSwitch:  ${ALICLOUD_VSWITCH_PUBLIC_A_ID}  (${ALICLOUD_VSWITCH_PUBLIC_A_CIDR})"

# ---------------------------------------------------------------------------
# Point clusterctl at the BYO template and export extra vars
# ---------------------------------------------------------------------------

export TEMPLATE_PATH="${TEMPLATE_PATH:-${REPO_ROOT}/templates/cluster-template-byo.yaml}"
export ALICLOUD_VPC_ID ALICLOUD_VPC_CIDR
export ALICLOUD_VSWITCH_PRIVATE_A_ID ALICLOUD_VSWITCH_PRIVATE_A_CIDR
export ALICLOUD_VSWITCH_PUBLIC_A_ID  ALICLOUD_VSWITCH_PUBLIC_A_CIDR
export ALICLOUD_ZONE_A
export ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME="${ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME:-drill-workload-cluster-control-plane}"
export ALICLOUD_NODE_RAM_ROLE_NAME="${ALICLOUD_NODE_RAM_ROLE_NAME:-drill-workload-cluster-nodes}"


echo "==> Using template: ${TEMPLATE_PATH}"
echo

# ---------------------------------------------------------------------------
# Delegate to the main deploy script
# ---------------------------------------------------------------------------

exec "${SCRIPT_DIR}/deploy-workload-cluster.sh" "$@"
