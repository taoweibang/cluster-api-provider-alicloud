#!/usr/bin/env bash
# deploy-workload-cluster-ack.sh — Deploy an ACK managed Kubernetes cluster
# using the CAPALI ACK template (templates/cluster-template-ack.yaml).
#
# ACK creates fully managed Kubernetes control planes on Alibaba Cloud (Container Service for Kubernetes).
# Unlike the default CAPALI template, no KubeadmControlPlane is involved; the control plane
# is provisioned by ACK and managed via AliCloudManagedControlPlane.
#
# Prerequisites:
#   1. Management cluster running with CAPALI and CAPI controllers (see create-kind-cluster.sh).
#   2. ACK feature gate enabled (default: true) — controller must be deployed with ACK=true.
#   3. ALICLOUD_REGION must point to a region where ACK is available.
#   4. Credentials must have ACK/CS permissions. Two identity modes:
#      a) Controller identity (default): capali-manager-credentials AK/SK must have ACK permissions.
#      b) AssumeRole identity: set CAPALI_ASSUME_ROLE_ARN to use AliCloudClusterRoleIdentity.
#         The target role needs the ACK reconcile policy:
#           clusteralicloudadm bootstrap ram print-policy --type ack-reconcile
#      Required permissions (either on controller identity or assumed role):
#      - cs:CreateCluster, cs:DescribeCluster*, cs:DeleteCluster
#      - cs:CreateClusterNodePool, cs:DescribeClusterNodePools, cs:DeleteClusterNodepool
#      - vpc:CreateVpc, vpc:DescribeVpcs, vpc:DeleteVpc (for CAPALI VPC reconciliation)
#      - ecs:DescribeSecurityGroups, ecs:CreateSecurityGroup (for security group reconciliation)

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
# Use cluster-template-ack-roleidentity.yaml when CAPALI_ASSUME_ROLE_ARN is set,
# otherwise fall back to the default controller-identity template.
if [ -n "${CAPALI_ASSUME_ROLE_ARN:-}" ] && [ -z "${TEMPLATE_PATH:-}" ]; then
  TEMPLATE_PATH="${REPO_ROOT}/templates/cluster-template-ack-roleidentity.yaml"
else
  TEMPLATE_PATH="${TEMPLATE_PATH:-${REPO_ROOT}/templates/cluster-template-ack.yaml}"
fi

NAMESPACE="${NAMESPACE:-default}"
CLUSTER_NAME="${CLUSTER_NAME:-drill-ack-cluster}"
ALICLOUD_REGION="${ALICLOUD_REGION:-cn-hangzhou}"
KUBERNETES_VERSION="${KUBERNETES_VERSION:-1.34.3-aliyun.1}"

# Template variables (must match cluster-template-ack.yaml variable names).
ALICLOUD_ACK_CLUSTER_TYPE="${ALICLOUD_ACK_CLUSTER_TYPE:-ManagedKubernetes}"
WORKER_MACHINE_COUNT="${WORKER_MACHINE_COUNT:-2}"
ALICLOUD_ACK_NODE_INSTANCE_TYPE="${ALICLOUD_ACK_NODE_INSTANCE_TYPE:-ecs.u1-c1m2.xlarge}"
ALICLOUD_ACK_IMAGE_TYPE="${ALICLOUD_ACK_IMAGE_TYPE:-AliyunLinux3ContainerOptimized}"

# VSwitch ID for ACK nodes — required by the template.
# Set to an existing VSwitch ID in your VPC. If empty, clusterctl will error.
ALICLOUD_VSWITCH_IDS="${ALICLOUD_VSWITCH_IDS:-vsw-bp1g4420yxwflga3itt80}"

# Optional: existing VPC ID. Leave empty to have CAPALI create a new VPC.
# Must be the VPC that contains the VSwitches in ALICLOUD_VSWITCH_IDS.
# vsw-bp1g4420yxwflga3itt80 belongs to vpc-bp184v9mlf8iw598560kp (default VPC).
ALICLOUD_VPC_ID="${ALICLOUD_VPC_ID:-vpc-bp184v9mlf8iw598560kp}"

# Optional: use a pre-existing ACK cluster ID (BYO cluster).
ACK_CLUSTER_ID="${ACK_CLUSTER_ID:-}"

# Optional: ECS key pair name for SSH access to worker nodes.
ALICLOUD_ACK_KEY_PAIR_NAME="${ALICLOUD_ACK_KEY_PAIR_NAME:-}"

# kube-proxy service forwarding mode: ipvs (recommended, default) or iptables.
ALICLOUD_ACK_PROXY_MODE="${ALICLOUD_ACK_PROXY_MODE:-ipvs}"

# Node timezone (e.g. Asia/Shanghai). Leave empty for region default.
ALICLOUD_ACK_TIMEZONE="${ALICLOUD_ACK_TIMEZONE:-Asia/Shanghai}"

# Terway CNI pod VSwitch (can be same as node VSwitch when using terway-eniip).
# Required when the template uses terway-eniip addon.
ALICLOUD_ACK_POD_VSWITCH_ID="${ALICLOUD_ACK_POD_VSWITCH_ID:-${ALICLOUD_VSWITCH_IDS:-vsw-bp1g4420yxwflga3itt80}}"

# Service CIDR — must not overlap with VPC CIDR. (Terway does not use pod CIDR.)
ALICLOUD_ACK_SERVICE_CIDR="${ALICLOUD_ACK_SERVICE_CIDR:-10.96.0.0/16}"

# Cluster deletion protection — prevents accidental deletion from console or API.
ALICLOUD_ACK_DELETION_PROTECTION="${ALICLOUD_ACK_DELETION_PROTECTION:-false}"

# SLS (Alibaba Cloud Log Service) log collection.
ALICLOUD_ACK_SLS_ENABLED="${ALICLOUD_ACK_SLS_ENABLED:-false}"
ALICLOUD_ACK_SLS_PROJECT="${ALICLOUD_ACK_SLS_PROJECT:-}"

# Optional: poll after apply until the Cluster Ready condition is True.
WATCH_INTERVAL_SECONDS="${WATCH_INTERVAL_SECONDS:-30}"
WATCH_TIMEOUT_SECONDS="${WATCH_TIMEOUT_SECONDS:-1800}"

# ---------------------------------------------------------------------------
# Corporate CA: load configuration and helper functions from corp-ca.sh.
# ---------------------------------------------------------------------------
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
    echo "Usage: $0 [--dry-run] [--watch] [--watch-only]"
    echo ""
    echo "  --dry-run     Render + client dry-run only (no kubectl apply)."
    echo "  --watch       After kubectl apply, poll until Cluster is Available (or timeout)."
    echo "  --watch-only  Skip apply; only poll (existing Cluster must exist)."
    echo ""
    echo "Key environment variables (must match cluster-template-ack.yaml):"
    echo "  NAMESPACE                        (default: default)"
    echo "  CLUSTER_NAME                     (default: drill-ack-cluster)"
    echo "  ALICLOUD_REGION                  (default: cn-hangzhou)"
    echo "  KUBERNETES_VERSION               ACK version e.g. 1.28.9-aliyun.1 (default: 1.28.9-aliyun.1)"
    echo "  ALICLOUD_ACK_CLUSTER_TYPE        (default: ManagedKubernetes)"
    echo "  WORKER_MACHINE_COUNT             (default: 2)"
    echo "  ALICLOUD_ACK_NODE_INSTANCE_TYPE  ECS instance type (default: ecs.c7.xlarge)"
    echo "  ALICLOUD_ACK_IMAGE_TYPE          (default: AliyunLinux3)"
    echo "  ALICLOUD_VSWITCH_IDS             VSwitch ID for node pool (REQUIRED)"
    echo "  ALICLOUD_VPC_ID                  Existing VPC ID (optional; empty = create new)"
    echo "  ACK_CLUSTER_ID                   Adopt a pre-existing ACK cluster ID (optional)"
    echo "  ALICLOUD_ACK_KEY_PAIR_NAME       ECS key pair for SSH to worker nodes (optional)"
    echo "  ALICLOUD_ACK_PROXY_MODE          kube-proxy mode: ipvs (default) or iptables"
    echo "  ALICLOUD_ACK_TIMEZONE            Node timezone, e.g. Asia/Shanghai (default)"
    echo "  ALICLOUD_ACK_POD_VSWITCH_ID      Pod VSwitch for Terway ENI (defaults to ALICLOUD_VSWITCH_IDS)"
    echo "  ALICLOUD_ACK_SERVICE_CIDR        Service CIDR (default: 10.96.0.0/16)"
    echo "  ALICLOUD_ACK_DELETION_PROTECTION Enable cluster deletion protection: true or false (default: false)"
    echo "  ALICLOUD_ACK_SLS_ENABLED         Enable SLS log collection: true or false (default: false)"
    echo "  ALICLOUD_ACK_SLS_PROJECT         SLS project name (optional, ACK auto-creates if empty)"
    echo "  CAPALI_ASSUME_ROLE_ARN           RAM role ARN for AssumeRole identity (optional, uses ack-roleidentity template)"
    echo "  WATCH_INTERVAL_SECONDS           (default: 30)"
    echo "  WATCH_TIMEOUT_SECONDS            (default: 1800)"
    echo ""
    echo "Note: ACK clusters do not use KubeadmControlPlane. The control plane is managed by"
    echo "  AliCloudManagedControlPlane and provisioned by Alibaba Container Service for Kubernetes."
    echo ""
    echo "Identity modes:"
    echo "  Default (no CAPALI_ASSUME_ROLE_ARN): uses controller identity (AK/SK or ECS metadata)."
    echo "  AssumeRole (set CAPALI_ASSUME_ROLE_ARN): uses AliCloudClusterRoleIdentity with STS AssumeRole."
    echo "    Print the required RAM policy: clusteralicloudadm bootstrap ram print-policy --type ack-reconcile"
    exit 0
    ;;
  *)
    echo "ERROR: unknown argument: ${arg}" >&2
    echo "Try: $0 --help" >&2
    exit 1
    ;;
  esac
done

if [ "${DRY_RUN}" -eq 1 ] && { [ "${WATCH_AFTER_APPLY}" -eq 1 ] || [ "${WATCH_ONLY}" -eq 1 ]; }; then
  echo "ERROR: --dry-run cannot be combined with --watch or --watch-only." >&2
  exit 1
fi

export CLUSTER_NAME NAMESPACE ALICLOUD_REGION KUBERNETES_VERSION
export ALICLOUD_ACK_CLUSTER_TYPE WORKER_MACHINE_COUNT
export ALICLOUD_ACK_NODE_INSTANCE_TYPE ALICLOUD_ACK_IMAGE_TYPE
export ALICLOUD_VSWITCH_IDS ALICLOUD_VPC_ID ACK_CLUSTER_ID
export ALICLOUD_ACK_KEY_PAIR_NAME ALICLOUD_ACK_PROXY_MODE ALICLOUD_ACK_TIMEZONE
export ALICLOUD_ACK_POD_VSWITCH_ID ALICLOUD_ACK_SERVICE_CIDR
export ALICLOUD_ACK_DELETION_PROTECTION
export ALICLOUD_ACK_SLS_ENABLED ALICLOUD_ACK_SLS_PROJECT
export CAPALI_ASSUME_ROLE_ARN="${CAPALI_ASSUME_ROLE_ARN:-}"

require_command() {
  local cmd="$1"
  if ! command -v "${cmd}" >/dev/null 2>&1; then
    echo "ERROR: required command not found: ${cmd}" >&2
    exit 1
  fi
}

require_env() {
  local name="$1"
  if [ -z "${!name:-}" ]; then
    echo "ERROR: required environment variable is not set: ${name}" >&2
    exit 1
  fi
}

# Poll until Cluster status.conditions[Available]==True (CAPI v1beta2) or timeout.
# ACK clusters do not have KubeadmControlPlane; poll AliCloudManagedControlPlane instead.
watch_ack_cluster() {
  local deadline=$(( $(date +%s) + WATCH_TIMEOUT_SECONDS ))
  local jp_available='{.status.conditions[?(@.type=="Available")].status}'
  local kubeconfig_patched=0
  local kubeconfig_endpoint_patched=0

  echo "==> Watching ACK Cluster '${CLUSTER_NAME}' in namespace '${NAMESPACE}'..."
  echo "    (ACK cluster provisioning typically takes 5-15 minutes)"
  echo "    interval=${WATCH_INTERVAL_SECONDS}s, timeout=${WATCH_TIMEOUT_SECONDS}s"

  while [ "$(date +%s)" -lt "${deadline}" ]; do
    echo "--- $(date -Iseconds) ---"

    if ! kubectl get cluster -n "${NAMESPACE}" "${CLUSTER_NAME}" &>/dev/null; then
      echo "ERROR: Cluster '${NAMESPACE}/${CLUSTER_NAME}' not found." >&2
      kubectl get clusters -A 2>/dev/null || true
      return 1
    fi
    kubectl get cluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o wide 2>/dev/null || true

    # Patch kubeconfig Secret with corporate CA as soon as it appears.
    if [ "${kubeconfig_patched}" -eq 0 ]; then
      if kubectl get secret -n "${NAMESPACE}" "${CLUSTER_NAME}-kubeconfig" &>/dev/null; then
        patch_kubeconfig_corp_ca "${NAMESPACE}" "${CLUSTER_NAME}-kubeconfig" && kubeconfig_patched=1
      fi
    elif [ "${kubeconfig_endpoint_patched}" -eq 0 ]; then
      patch_kubeconfig_corp_ca "${NAMESPACE}" "${CLUSTER_NAME}-kubeconfig" && kubeconfig_endpoint_patched=1
    fi

    # Show AliCloudManagedControlPlane status (name is <cluster>-control-plane).
    local mcp_name="${CLUSTER_NAME}-control-plane"
    if kubectl get alicloudmanagedcontrolplane -n "${NAMESPACE}" "${mcp_name}" &>/dev/null; then
      kubectl get alicloudmanagedcontrolplane -n "${NAMESPACE}" "${mcp_name}" -o wide 2>/dev/null || true
      local mcp_ready mcp_cluster_id
      mcp_ready=$(kubectl get alicloudmanagedcontrolplane -n "${NAMESPACE}" "${mcp_name}" \
        -o jsonpath='{.status.ready}' 2>/dev/null || echo "")
      mcp_cluster_id=$(kubectl get alicloudmanagedcontrolplane -n "${NAMESPACE}" "${mcp_name}" \
        -o jsonpath='{.status.ackClusterID}' 2>/dev/null || echo "")
      echo "    AliCloudManagedControlPlane ready=${mcp_ready:-<empty>} ackClusterID=${mcp_cluster_id:-<empty>}"
    else
      echo "    (AliCloudManagedControlPlane '${mcp_name}' not found yet)"
    fi

    # Show AliCloudManagedMachinePools.
    kubectl get alicloudmanagedmachinepool -n "${NAMESPACE}" \
      -l "cluster.x-k8s.io/cluster-name=${CLUSTER_NAME}" -o wide 2>/dev/null || true

    local avail
    avail=$(kubectl get cluster -n "${NAMESPACE}" "${CLUSTER_NAME}" \
      -o "jsonpath=${jp_available}" 2>/dev/null || echo "")
    if [ "${avail}" = "True" ]; then
      echo "==> ACK Cluster reports Available=True."
      kubectl get cluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o wide
      kubectl get alicloudmanagedcontrolplane -n "${NAMESPACE}" "${mcp_name}" -o wide 2>/dev/null || true
      kubectl get alicloudmanagedmachinepool -n "${NAMESPACE}" \
        -l "cluster.x-k8s.io/cluster-name=${CLUSTER_NAME}" -o wide 2>/dev/null || true
      echo ""
      echo "==> Retrieve kubeconfig:"
      echo "    kubectl get secret -n ${NAMESPACE} ${CLUSTER_NAME}-kubeconfig -o jsonpath='{.data.value}' | base64 -d > /tmp/${CLUSTER_NAME}.kubeconfig"
      return 0
    fi

    sleep "${WATCH_INTERVAL_SECONDS}"
  done

  echo "ERROR: watch timed out after ${WATCH_TIMEOUT_SECONDS}s (Cluster Available not True)." >&2
  echo "Hints:" >&2
  echo "  kubectl describe alicloudmanagedcontrolplane -n ${NAMESPACE} ${CLUSTER_NAME}-control-plane" >&2
  echo "  kubectl get alicloudmanagedmachinepool -n ${NAMESPACE} -l cluster.x-k8s.io/cluster-name=${CLUSTER_NAME} -o yaml" >&2
  echo "  kubectl logs -n capali-system deploy/capali-controller-manager --tail=100" >&2
  return 1
}

require_command kubectl

if [ "${WATCH_ONLY}" -eq 1 ]; then
  watch_ack_cluster
  exit $?
fi

require_command clusterctl

if [ ! -f "${TEMPLATE_PATH}" ]; then
  echo "ERROR: ACK cluster template not found: ${TEMPLATE_PATH}" >&2
  echo "Expected: ${TEMPLATE_PATH}" >&2
  exit 1
fi

require_env ALICLOUD_REGION

if [ "${DRY_RUN}" -eq 0 ]; then
  echo "==> Validating management cluster prerequisites..."
  kubectl get deployment capi-controller-manager -n capi-system >/dev/null
  kubectl get deployment capali-controller-manager -n capali-system >/dev/null

  # Verify ACK CRDs are registered.
  if ! kubectl get crd alicloudmanagedclusters.infrastructure.cluster.x-k8s.io &>/dev/null; then
    echo "ERROR: AliCloudManagedCluster CRD not found. ACK feature gate may not be enabled." >&2
    echo "       Ensure the CAPALI controller was deployed with ACK=true feature gate." >&2
    exit 1
  fi
  if ! kubectl get crd alicloudmanagedcontrolplanes.controlplane.cluster.x-k8s.io &>/dev/null; then
    echo "ERROR: AliCloudManagedControlPlane CRD not found. ACK feature gate may not be enabled." >&2
    exit 1
  fi

  echo "==> Ensuring namespace '${NAMESPACE}' exists..."
  kubectl create namespace "${NAMESPACE}" --dry-run=client -o yaml | kubectl apply -f -
else
  echo "==> Dry-run: skipping management cluster checks and namespace apply."
fi

echo "==> Generating ACK workload cluster manifest from template..."
echo "    CLUSTER_NAME=${CLUSTER_NAME}"
echo "    NAMESPACE=${NAMESPACE}"
echo "    ALICLOUD_REGION=${ALICLOUD_REGION}"
echo "    KUBERNETES_VERSION=${KUBERNETES_VERSION}"
echo "    ALICLOUD_ACK_CLUSTER_TYPE=${ALICLOUD_ACK_CLUSTER_TYPE}"
echo "    WORKER_MACHINE_COUNT=${WORKER_MACHINE_COUNT}"
echo "    ALICLOUD_ACK_NODE_INSTANCE_TYPE=${ALICLOUD_ACK_NODE_INSTANCE_TYPE}"
echo "    ALICLOUD_ACK_IMAGE_TYPE=${ALICLOUD_ACK_IMAGE_TYPE}"
echo "    ALICLOUD_VSWITCH_IDS=${ALICLOUD_VSWITCH_IDS:-<unset - REQUIRED for node pool>}"
echo "    ALICLOUD_VPC_ID=${ALICLOUD_VPC_ID:-<unset, new VPC will be created>}"
echo "    ACK_CLUSTER_ID=${ACK_CLUSTER_ID:-<unset, new cluster will be created>}"
echo "    ALICLOUD_ACK_KEY_PAIR_NAME=${ALICLOUD_ACK_KEY_PAIR_NAME:-<unset, SSH key pair not configured>}"
echo "    ALICLOUD_ACK_PROXY_MODE=${ALICLOUD_ACK_PROXY_MODE}"
echo "    ALICLOUD_ACK_TIMEZONE=${ALICLOUD_ACK_TIMEZONE}"
echo "    ALICLOUD_ACK_POD_VSWITCH_ID=${ALICLOUD_ACK_POD_VSWITCH_ID:-<defaults to ALICLOUD_VSWITCH_IDS>}"
echo "    ALICLOUD_ACK_SERVICE_CIDR=${ALICLOUD_ACK_SERVICE_CIDR}"
echo "    ALICLOUD_ACK_DELETION_PROTECTION=${ALICLOUD_ACK_DELETION_PROTECTION}"
echo "    ALICLOUD_ACK_SLS_ENABLED=${ALICLOUD_ACK_SLS_ENABLED}"
echo "    ALICLOUD_ACK_SLS_PROJECT=${ALICLOUD_ACK_SLS_PROJECT:-<unset, ACK auto-creates>}"
echo "    CAPALI_ASSUME_ROLE_ARN=${CAPALI_ASSUME_ROLE_ARN:-<unset, using controller identity>}"
echo "    TEMPLATE_PATH=${TEMPLATE_PATH}"

if [ "${DRY_RUN}" -eq 1 ]; then
  tmp_yaml="$(mktemp)"
  trap 'rm -f "${tmp_yaml}"' EXIT
  clusterctl generate cluster "${CLUSTER_NAME}" \
    --target-namespace "${NAMESPACE}" \
    --kubernetes-version "${KUBERNETES_VERSION}" \
    --from "${TEMPLATE_PATH}" > "${tmp_yaml}"
  if ! [ -s "${tmp_yaml}" ]; then
    echo "ERROR: clusterctl produced an empty manifest." >&2
    exit 1
  fi
  if kubectl get crd alicloudmanagedclusters.infrastructure.cluster.x-k8s.io >/dev/null 2>&1; then
    kubectl apply --dry-run=client -f "${tmp_yaml}"
    echo "==> Dry-run OK (clusterctl + kubectl client dry-run; nothing applied)."
  else
    echo "==> Dry-run OK (clusterctl rendered template; kubectl dry-run skipped — CAPALI CRDs not on current cluster)."
    cat "${tmp_yaml}"
  fi
  exit 0
fi

clusterctl generate cluster "${CLUSTER_NAME}" \
  --target-namespace "${NAMESPACE}" \
  --kubernetes-version "${KUBERNETES_VERSION}" \
  --from "${TEMPLATE_PATH}" | kubectl apply -f -

echo "==> ACK workload cluster manifest applied."
echo ""
echo "--- Cluster API resources ---"
kubectl get cluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o wide 2>/dev/null || true

echo ""
echo "--- CAPALI ACK resources ---"
kubectl get alicloudmanagedcluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o wide 2>/dev/null || true
kubectl get alicloudmanagedcontrolplane -n "${NAMESPACE}" "${CLUSTER_NAME}" -o wide 2>/dev/null || true
kubectl get alicloudmanagedmachinepool -n "${NAMESPACE}" \
  -l "cluster.x-k8s.io/cluster-name=${CLUSTER_NAME}" -o wide 2>/dev/null || true

echo ""
if [ "${WATCH_AFTER_APPLY}" -eq 1 ]; then
  watch_ack_cluster
  echo ""
fi

echo "==> Next steps:"
echo "    Watch cluster: NAMESPACE=${NAMESPACE} CLUSTER_NAME=${CLUSTER_NAME} $0 --watch-only"
echo "    Get kubeconfig: kubectl get secret -n ${NAMESPACE} ${CLUSTER_NAME}-kubeconfig -o jsonpath='{.data.value}' | base64 -d"
echo "    Delete cluster: kubectl delete cluster -n ${NAMESPACE} ${CLUSTER_NAME}"
