#!/usr/bin/env bash
# provision-byo-infra.sh — create (or delete) the AliCloud resources required
# by cluster-template-byo.yaml before deploying a workload cluster.
#
# Creates:
#   - VPC
#   - Internet Gateway (implicitly present on every VPC in AliCloud)
#   - Private VSwitch  (for ECS instances)
#   - Public VSwitch   (for NAT Gateway EIP and SLB)
#   - NAT Gateway      (for outbound internet access from private nodes)
#   - EIP              (attached to the NAT Gateway)
#   - SNAT entry       (routes private VSwitch egress through the EIP)
#
# After creation all IDs are written to hack/drill/byo-infra.env so that
# deploy-workload-cluster-byo.sh can source them automatically.
#
# Usage:
#   CLUSTER_NAME=drill-byo ALICLOUD_REGION=cn-hangzhou ALICLOUD_ZONE_A=cn-hangzhou-a \
#     ./hack/drill/provision-byo-infra.sh
#
#   ./hack/drill/provision-byo-infra.sh delete   # tear down in reverse order
#
# Environment variables (all have defaults):
#   CLUSTER_NAME          — used to name resources (default: drill-byo-cluster)
#   ALICLOUD_REGION       — AliCloud region                (required)
#   ALICLOUD_ZONE_A       — AZ for VSwitches               (default: ${ALICLOUD_REGION}-a)
#   BYO_VPC_CIDR          — VPC CIDR block                 (default: 10.0.0.0/8)
#   BYO_PRIVATE_CIDR      — private VSwitch CIDR           (default: 10.0.0.0/24)
#   BYO_PUBLIC_CIDR       — public VSwitch CIDR            (default: 10.0.1.0/24)
#
# Credentials are loaded from the capali-manager-credentials Secret in the
# management cluster (same pattern as deploy-workload-cluster.sh).  Set
# ALIBABA_CLOUD_ACCESS_KEY_ID and ALIBABA_CLOUD_ACCESS_KEY_SECRET in your shell
# to skip the kubectl lookup.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
ENV_FILE="${SCRIPT_DIR}/byo-infra.env"

CLUSTER_NAME="${CLUSTER_NAME:-drill-byo-cluster}"
ALICLOUD_REGION="${ALICLOUD_REGION:-us-east-1}"
ALICLOUD_ZONE_A="${ALICLOUD_ZONE_A:-us-east-1a}"
BYO_VPC_CIDR="${BYO_VPC_CIDR:-10.0.0.0/8}"
BYO_PRIVATE_CIDR="${BYO_PRIVATE_CIDR:-10.0.0.0/24}"
BYO_PUBLIC_CIDR="${BYO_PUBLIC_CIDR:-10.0.1.0/24}"

# Seconds to wait between create calls for eventual-consistency (NAT/EIP).
POLL_INTERVAL="${POLL_INTERVAL:-5}"

SUBCOMMAND="${1:-create}"

# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------

log()  { echo "==> $*"; }
info() { echo "    $*"; }
die()  { echo "ERROR: $*" >&2; exit 1; }

require_command() {
  local cmd="$1"
  command -v "${cmd}" >/dev/null 2>&1 || die "required command not found: ${cmd}"
}

require_env() {
  local name="$1"
  [ -n "${!name:-}" ] || die "required environment variable is not set: ${name}"
}

# Load AliCloud credentials from the capali-manager-credentials Secret unless
# they are already present in the environment.
load_credentials() {
  if [ -n "${ALIBABA_CLOUD_ACCESS_KEY_ID:-}" ] && [ -n "${ALIBABA_CLOUD_ACCESS_KEY_SECRET:-}" ]; then
    info "Using AliCloud credentials from environment."
    return
  fi

  if ! command -v kubectl >/dev/null 2>&1; then
    die "kubectl not found and ALIBABA_CLOUD_ACCESS_KEY_ID/SECRET not set. Provide credentials via env."
  fi

  log "Loading AliCloud credentials from capali-manager-credentials Secret..."
  ALIBABA_CLOUD_ACCESS_KEY_ID="$(kubectl get secret capali-manager-credentials \
    -n capali-system \
    -o jsonpath='{.data.accessKeyID}' 2>/dev/null | base64 -d || true)"
  ALIBABA_CLOUD_ACCESS_KEY_SECRET="$(kubectl get secret capali-manager-credentials \
    -n capali-system \
    -o jsonpath='{.data.accessKeySecret}' 2>/dev/null | base64 -d || true)"

  # Fallback key names used in some drill setups.
  if [ -z "${ALIBABA_CLOUD_ACCESS_KEY_ID}" ]; then
    ALIBABA_CLOUD_ACCESS_KEY_ID="$(kubectl get secret capali-manager-credentials \
      -n capali-system \
      -o jsonpath='{.data.ALIBABA_CLOUD_ACCESS_KEY_ID}' 2>/dev/null | base64 -d || true)"
    ALIBABA_CLOUD_ACCESS_KEY_SECRET="$(kubectl get secret capali-manager-credentials \
      -n capali-system \
      -o jsonpath='{.data.ALIBABA_CLOUD_ACCESS_KEY_SECRET}' 2>/dev/null | base64 -d || true)"
  fi

  [ -n "${ALIBABA_CLOUD_ACCESS_KEY_ID}" ]     || die "Could not load accessKeyID from capali-manager-credentials."
  [ -n "${ALIBABA_CLOUD_ACCESS_KEY_SECRET}" ] || die "Could not load accessKeySecret from capali-manager-credentials."

  export ALIBABA_CLOUD_ACCESS_KEY_ID ALIBABA_CLOUD_ACCESS_KEY_SECRET
  info "Credentials loaded."
}

# Run an aliyun CLI call and return the raw JSON.
# --secure forces HTTPS; plain HTTP (the default) is blocked by corporate TLS inspection proxies.
# --endpoint uses the regional endpoint (e.g. vpc.cn-hangzhou.aliyuncs.com) to avoid DNS
# lookup failures for the global endpoint vpc.aliyuncs.com in restricted networks.
# --retry-count 3 handles transient DNS resolution failures in corporate network environments.
aliyun_call() {
  local product="${1}" ; shift
  local endpoint="${product}.${ALICLOUD_REGION}.aliyuncs.com"
  command aliyun "${product}" "$@" \
    --RegionId "${ALICLOUD_REGION}" \
    --secure \
    --endpoint "${endpoint}" \
    --retry-count 3
}

# Parse a single JSON field from stdin using python3 (no jq dependency).
json_field() {
  local field="$1"
  python3 -c "import sys,json; d=json.load(sys.stdin); print(d$(echo "${field}" | sed 's/\./\]\["/g; s/^/\["/' | sed 's/$/"]/') )"
}

# Poll until a resource reaches the expected status.
# check_cmd must print the status string to stdout (e.g. "Available").
wait_for_status() {
  local resource="$1"   # display name, e.g. "VPC vpc-xxx"
  local check_cmd="$2"  # shell command that prints the current status string
  local expected="$3"   # e.g. "Available"
  local timeout="${4:-120}"
  local elapsed=0

  info "Waiting for ${resource} to reach status '${expected}'..."
  while true; do
    local status
    status=$(eval "${check_cmd}" 2>/dev/null || echo "unknown")
    if [ "${status}" = "${expected}" ]; then
      info "${resource} is ${expected}."
      return 0
    fi
    if [ "${elapsed}" -ge "${timeout}" ]; then
      die "Timed out waiting for ${resource} to reach '${expected}' (current: ${status})."
    fi
    sleep "${POLL_INTERVAL}"
    elapsed=$((elapsed + POLL_INTERVAL))
  done
}

# ---------------------------------------------------------------------------
# CREATE path
# ---------------------------------------------------------------------------

cmd_create() {
  require_env ALICLOUD_REGION

  # Derive zone default if not set.
  ALICLOUD_ZONE_A="${ALICLOUD_ZONE_A:-${ALICLOUD_REGION}-a}"

  log "Provisioning BYO infrastructure for cluster '${CLUSTER_NAME}' in ${ALICLOUD_REGION} / ${ALICLOUD_ZONE_A}"
  info "VPC CIDR:     ${BYO_VPC_CIDR}"
  info "Private CIDR: ${BYO_PRIVATE_CIDR}"
  info "Public CIDR:  ${BYO_PUBLIC_CIDR}"

  # --- VPC ---
  log "Creating VPC..."
  VPC_RESPONSE=$(aliyun_call vpc CreateVpc \
    --CidrBlock "${BYO_VPC_CIDR}" \
    --VpcName "${CLUSTER_NAME}-vpc" \
    --Description "BYO VPC for CAPALI cluster ${CLUSTER_NAME}")
  ALICLOUD_VPC_ID=$(echo "${VPC_RESPONSE}" | python3 -c "import sys,json; print(json.load(sys.stdin)['VpcId'])")
  info "VPC created: ${ALICLOUD_VPC_ID}"

  wait_for_status "VPC ${ALICLOUD_VPC_ID}" \
    "aliyun_call vpc DescribeVpcs --VpcId ${ALICLOUD_VPC_ID} | python3 -c \"import sys,json; d=json.load(sys.stdin); print(d['Vpcs']['Vpc'][0]['Status'])\"" \
    "Available"

  # --- Private VSwitch ---
  log "Creating private VSwitch..."
  PRIV_VSW_RESPONSE=$(aliyun_call vpc CreateVSwitch \
    --VpcId "${ALICLOUD_VPC_ID}" \
    --CidrBlock "${BYO_PRIVATE_CIDR}" \
    --ZoneId "${ALICLOUD_ZONE_A}" \
    --VSwitchName "${CLUSTER_NAME}-private-${ALICLOUD_ZONE_A}")
  ALICLOUD_VSWITCH_PRIVATE_A_ID=$(echo "${PRIV_VSW_RESPONSE}" | python3 -c "import sys,json; print(json.load(sys.stdin)['VSwitchId'])")
  info "Private VSwitch created: ${ALICLOUD_VSWITCH_PRIVATE_A_ID}"

  # --- Public VSwitch ---
  log "Creating public VSwitch..."
  PUB_VSW_RESPONSE=$(aliyun_call vpc CreateVSwitch \
    --VpcId "${ALICLOUD_VPC_ID}" \
    --CidrBlock "${BYO_PUBLIC_CIDR}" \
    --ZoneId "${ALICLOUD_ZONE_A}" \
    --VSwitchName "${CLUSTER_NAME}-public-${ALICLOUD_ZONE_A}")
  ALICLOUD_VSWITCH_PUBLIC_A_ID=$(echo "${PUB_VSW_RESPONSE}" | python3 -c "import sys,json; print(json.load(sys.stdin)['VSwitchId'])")
  info "Public VSwitch created: ${ALICLOUD_VSWITCH_PUBLIC_A_ID}"

  # Wait for both VSwitches to be available.
  for vsw_id in "${ALICLOUD_VSWITCH_PRIVATE_A_ID}" "${ALICLOUD_VSWITCH_PUBLIC_A_ID}"; do
    wait_for_status "VSwitch ${vsw_id}" \
      "aliyun_call vpc DescribeVSwitches --VSwitchId ${vsw_id} | python3 -c \"import sys,json; d=json.load(sys.stdin); print(d['VSwitches']['VSwitch'][0]['Status'])\"" \
      "Available"
  done

  # ---------------------------------------------------------------------------
  # Tag BYO resources for CAPALI and the AliCloud CCM
  # ---------------------------------------------------------------------------
  # Tag key convention (mirrors CAPA BYO subnet tagging):
  #   kubernetes.io/cluster/<name>=shared  — CCM discovers the VPC/VSwitch;
  #                                          CAPALI sees "shared" (not "owned") and skips deletion.
  #   kubernetes.io/role/internal-slb=1    — CCM selects this VSwitch for internal SLBs.
  #   kubernetes.io/role/slb=1             — CCM selects this VSwitch for internet-facing SLBs.
  # Note: AliCloud uses "slb" (Server Load Balancer) instead of AWS "elb".
  log "Tagging BYO resources with shared lifecycle and CCM role tags..."

  # VPC — shared lifecycle only (no LB-role tag needed at VPC level)
  aliyun_call vpc TagResources \
    --ResourceType VPC \
    --ResourceId.1 "${ALICLOUD_VPC_ID}" \
    --Tag.1.Key "kubernetes.io/cluster/${CLUSTER_NAME}" \
    --Tag.1.Value "shared" >/dev/null
  info "Tagged VPC ${ALICLOUD_VPC_ID}: kubernetes.io/cluster/${CLUSTER_NAME}=shared"

  # Private VSwitch — shared + internal-slb
  aliyun_call vpc TagResources \
    --ResourceType VSWITCH \
    --ResourceId.1 "${ALICLOUD_VSWITCH_PRIVATE_A_ID}" \
    --Tag.1.Key "kubernetes.io/cluster/${CLUSTER_NAME}" \
    --Tag.1.Value "shared" \
    --Tag.2.Key "kubernetes.io/role/internal-slb" \
    --Tag.2.Value "1" >/dev/null
  info "Tagged private VSwitch ${ALICLOUD_VSWITCH_PRIVATE_A_ID}: shared + internal-slb"

  # Public VSwitch — shared + slb
  aliyun_call vpc TagResources \
    --ResourceType VSWITCH \
    --ResourceId.1 "${ALICLOUD_VSWITCH_PUBLIC_A_ID}" \
    --Tag.1.Key "kubernetes.io/cluster/${CLUSTER_NAME}" \
    --Tag.1.Value "shared" \
    --Tag.2.Key "kubernetes.io/role/slb" \
    --Tag.2.Value "1" >/dev/null
  info "Tagged public VSwitch ${ALICLOUD_VSWITCH_PUBLIC_A_ID}: shared + slb"

  # --- EIP for NAT Gateway ---
  log "Allocating EIP for NAT Gateway..."
  EIP_RESPONSE=$(aliyun_call vpc AllocateEipAddress \
    --Bandwidth 100 \
    --InternetChargeType PayByTraffic \
    --Name "${CLUSTER_NAME}-nat-eip")
  BYO_EIP_ID=$(echo "${EIP_RESPONSE}" | python3 -c "import sys,json; print(json.load(sys.stdin)['AllocationId'])")
  BYO_EIP_ADDRESS=$(echo "${EIP_RESPONSE}" | python3 -c "import sys,json; print(json.load(sys.stdin)['EipAddress'])")
  info "EIP allocated: ${BYO_EIP_ID} (${BYO_EIP_ADDRESS})"

  # --- NAT Gateway ---
  log "Creating NAT Gateway in public VSwitch..."
  NAT_RESPONSE=$(aliyun_call vpc CreateNatGateway \
    --VpcId "${ALICLOUD_VPC_ID}" \
    --VSwitchId "${ALICLOUD_VSWITCH_PUBLIC_A_ID}" \
    --NatType Enhanced \
    --InternetChargeType PayByLcu \
    --Name "${CLUSTER_NAME}-nat")
  BYO_NAT_ID=$(echo "${NAT_RESPONSE}" | python3 -c "import sys,json; print(json.load(sys.stdin)['NatGatewayId'])")
  info "NAT Gateway created: ${BYO_NAT_ID}"

  # NAT Gateway takes time to become Available.
  wait_for_status "NAT Gateway ${BYO_NAT_ID}" \
    "aliyun_call vpc DescribeNatGateways --NatGatewayId ${BYO_NAT_ID} | python3 -c \"import sys,json; d=json.load(sys.stdin); print(d['NatGateways']['NatGateway'][0]['Status'])\"" \
    "Available" 180

  # --- Attach EIP to NAT Gateway ---
  log "Associating EIP with NAT Gateway..."
  aliyun_call vpc AssociateEipAddress \
    --AllocationId "${BYO_EIP_ID}" \
    --InstanceId "${BYO_NAT_ID}" \
    --InstanceType Nat >/dev/null
  info "EIP ${BYO_EIP_ID} associated with NAT Gateway ${BYO_NAT_ID}."

  # Wait for EIP to be InUse.
  wait_for_status "EIP ${BYO_EIP_ID}" \
    "aliyun_call vpc DescribeEipAddresses --AllocationId ${BYO_EIP_ID} | python3 -c \"import sys,json; d=json.load(sys.stdin); print(d['EipAddresses']['EipAddress'][0]['Status'])\"" \
    "InUse"

  # --- SNAT entry: route private VSwitch egress through the NAT EIP ---
  log "Creating SNAT entry for private VSwitch..."
  aliyun_call vpc CreateSnatEntry \
    --SnatTableId "$(aliyun_call vpc DescribeNatGateways --NatGatewayId "${BYO_NAT_ID}" | \
        python3 -c "import sys,json; d=json.load(sys.stdin); print(d['NatGateways']['NatGateway'][0]['SnatTableIds']['SnatTableId'][0])")" \
    --SourceVSwitchId "${ALICLOUD_VSWITCH_PRIVATE_A_ID}" \
    --SnatIp "${BYO_EIP_ADDRESS}" \
    --SnatEntryName "${CLUSTER_NAME}-snat" >/dev/null
  info "SNAT entry created."

  # ---------------------------------------------------------------------------
  # Write byo-infra.env
  # ---------------------------------------------------------------------------
  log "Writing provisioned IDs to ${ENV_FILE}..."
  cat > "${ENV_FILE}" <<EOF
# Auto-generated by hack/drill/provision-byo-infra.sh
# Source this file before running deploy-workload-cluster-byo.sh.
# DO NOT COMMIT — this file is in .gitignore.

export CLUSTER_NAME="${CLUSTER_NAME}"
export ALICLOUD_REGION="${ALICLOUD_REGION}"
export ALICLOUD_ZONE_A="${ALICLOUD_ZONE_A}"

# BYO VPC
export ALICLOUD_VPC_ID="${ALICLOUD_VPC_ID}"
export ALICLOUD_VPC_CIDR="${BYO_VPC_CIDR}"

# BYO VSwitches
export ALICLOUD_VSWITCH_PRIVATE_A_ID="${ALICLOUD_VSWITCH_PRIVATE_A_ID}"
export ALICLOUD_VSWITCH_PRIVATE_A_CIDR="${BYO_PRIVATE_CIDR}"
export ALICLOUD_VSWITCH_PUBLIC_A_ID="${ALICLOUD_VSWITCH_PUBLIC_A_ID}"
export ALICLOUD_VSWITCH_PUBLIC_A_CIDR="${BYO_PUBLIC_CIDR}"

# Supporting resources (not referenced by the template; used by the delete subcommand)
export BYO_NAT_ID="${BYO_NAT_ID}"
export BYO_EIP_ID="${BYO_EIP_ID}"
EOF
  info "Written: ${ENV_FILE}"

  echo
  log "BYO infrastructure provisioned successfully."
  echo
  echo "    VPC:             ${ALICLOUD_VPC_ID}  (${BYO_VPC_CIDR})"
  echo "    Private VSwitch: ${ALICLOUD_VSWITCH_PRIVATE_A_ID}  (${BYO_PRIVATE_CIDR})"
  echo "    Public VSwitch:  ${ALICLOUD_VSWITCH_PUBLIC_A_ID}  (${BYO_PUBLIC_CIDR})"
  echo "    NAT Gateway:     ${BYO_NAT_ID}"
  echo "    EIP:             ${BYO_EIP_ID} (${BYO_EIP_ADDRESS})"
  echo
  echo "Next step — deploy workload cluster:"
  echo "    CLUSTER_NAME=${CLUSTER_NAME} ALICLOUD_REGION=${ALICLOUD_REGION} \\"
  echo "      ./hack/drill/deploy-workload-cluster-byo.sh --watch"
}

# ---------------------------------------------------------------------------
# DELETE path
# ---------------------------------------------------------------------------

cmd_delete() {
  require_env ALICLOUD_REGION

  # Source byo-infra.env if it exists and no IDs are already set.
  if [ -f "${ENV_FILE}" ]; then
    # shellcheck source=/dev/null
    source "${ENV_FILE}"
    info "Loaded resource IDs from ${ENV_FILE}."
  fi

  # Allow overriding individual IDs via env.
  ALICLOUD_VPC_ID="${ALICLOUD_VPC_ID:-}"
  BYO_NAT_ID="${BYO_NAT_ID:-}"
  BYO_EIP_ID="${BYO_EIP_ID:-}"
  ALICLOUD_VSWITCH_PRIVATE_A_ID="${ALICLOUD_VSWITCH_PRIVATE_A_ID:-}"
  ALICLOUD_VSWITCH_PUBLIC_A_ID="${ALICLOUD_VSWITCH_PUBLIC_A_ID:-}"

  if [ -z "${ALICLOUD_VPC_ID}" ]; then
    die "ALICLOUD_VPC_ID is not set. Source ${ENV_FILE} or set it manually."
  fi

  log "Deleting BYO infrastructure for cluster '${CLUSTER_NAME}' in ${ALICLOUD_REGION}..."
  echo "  VPC:             ${ALICLOUD_VPC_ID}"
  echo "  Private VSwitch: ${ALICLOUD_VSWITCH_PRIVATE_A_ID:-<not set>}"
  echo "  Public VSwitch:  ${ALICLOUD_VSWITCH_PUBLIC_A_ID:-<not set>}"
  echo "  NAT Gateway:     ${BYO_NAT_ID:-<not set>}"
  echo "  EIP:             ${BYO_EIP_ID:-<not set>}"
  echo
  read -r -p "Confirm deletion of these resources? [y/N] " confirm
  [ "${confirm}" = "y" ] || [ "${confirm}" = "Y" ] || { echo "Aborted."; exit 0; }

  # Delete SNAT entry (implicitly removed with NAT Gateway, but attempt explicitly).
  if [ -n "${BYO_NAT_ID}" ]; then
    log "Deleting SNAT entries..."
    SNAT_TABLE_ID=$(aliyun_call vpc DescribeNatGateways \
      --NatGatewayId "${BYO_NAT_ID}" 2>/dev/null | \
      python3 -c "
import sys,json
d=json.load(sys.stdin)
gws=d.get('NatGateways',{}).get('NatGateway',[])
if gws: print(gws[0].get('SnatTableIds',{}).get('SnatTableId',[''])[0])
" 2>/dev/null || true)
    if [ -n "${SNAT_TABLE_ID}" ]; then
      # List and delete each SNAT entry.
      aliyun_call vpc DescribeSnatTableEntries \
        --SnatTableId "${SNAT_TABLE_ID}" 2>/dev/null | \
        python3 -c "
import sys,json
d=json.load(sys.stdin)
for e in d.get('SnatTableEntries',{}).get('SnatTableEntry',[]):
    print(e['SnatEntryId'])
" 2>/dev/null | while read -r entry_id; do
          aliyun_call vpc DeleteSnatEntry \
            --SnatTableId "${SNAT_TABLE_ID}" \
            --SnatEntryId "${entry_id}" >/dev/null 2>&1 || true
          info "Deleted SNAT entry ${entry_id}."
        done
    fi

    # Unassociate EIP before deleting NAT.
    if [ -n "${BYO_EIP_ID}" ]; then
      log "Unassociating EIP from NAT Gateway..."
      aliyun_call vpc UnassociateEipAddress \
        --AllocationId "${BYO_EIP_ID}" \
        --InstanceId "${BYO_NAT_ID}" \
        --InstanceType Nat >/dev/null 2>&1 || true
      sleep "${POLL_INTERVAL}"
    fi

    log "Deleting NAT Gateway ${BYO_NAT_ID}..."
    aliyun_call vpc DeleteNatGateway \
      --NatGatewayId "${BYO_NAT_ID}" --Force true >/dev/null 2>&1 || true

    # Wait for NAT to disappear before removing EIP.
    local elapsed=0
    while aliyun_call vpc DescribeNatGateways \
        --NatGatewayId "${BYO_NAT_ID}" 2>/dev/null | \
        python3 -c "import sys,json; d=json.load(sys.stdin); exit(0 if d.get('NatGateways',{}).get('NatGateway') else 1)" 2>/dev/null; do
      sleep "${POLL_INTERVAL}"
      elapsed=$((elapsed + POLL_INTERVAL))
      [ "${elapsed}" -lt 120 ] || break
    done
    info "NAT Gateway deleted."
  fi

  # Release EIP.
  if [ -n "${BYO_EIP_ID}" ]; then
    log "Releasing EIP ${BYO_EIP_ID}..."
    aliyun_call vpc ReleaseEipAddress \
      --AllocationId "${BYO_EIP_ID}" >/dev/null 2>&1 || info "EIP release failed or already released."
    sleep "${POLL_INTERVAL}"
  fi

  # Delete VSwitches.
  for vsw_id in "${ALICLOUD_VSWITCH_PRIVATE_A_ID:-}" "${ALICLOUD_VSWITCH_PUBLIC_A_ID:-}"; do
    [ -n "${vsw_id}" ] || continue
    log "Deleting VSwitch ${vsw_id}..."
    aliyun_call vpc DeleteVSwitch \
      --VSwitchId "${vsw_id}" >/dev/null 2>&1 || info "VSwitch ${vsw_id} deletion failed or already deleted."
  done

  # Delete VPC.
  log "Deleting VPC ${ALICLOUD_VPC_ID}..."
  aliyun_call vpc DeleteVpc \
    --VpcId "${ALICLOUD_VPC_ID}" >/dev/null 2>&1 || info "VPC deletion failed or already deleted."

  # Remove env file.
  if [ -f "${ENV_FILE}" ]; then
    rm -f "${ENV_FILE}"
    info "Removed ${ENV_FILE}."
  fi

  log "BYO infrastructure deleted."
}

# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------

require_command aliyun
require_command python3

load_credentials

case "${SUBCOMMAND}" in
  create) cmd_create ;;
  delete) cmd_delete ;;
  *)
    echo "Usage: $0 [create|delete]" >&2
    echo "  create  — provision VPC, VSwitches, NAT Gateway, EIP, SNAT (default)" >&2
    echo "  delete  — tear down resources listed in byo-infra.env" >&2
    exit 1
    ;;
esac
