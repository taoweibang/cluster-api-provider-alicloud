#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
TEMPLATE_PATH="${TEMPLATE_PATH:-${REPO_ROOT}/templates/cluster-template.yaml}"

NAMESPACE="${NAMESPACE:-default}"
CLUSTER_NAME="${CLUSTER_NAME:-drill-workload-cluster}"
ALICLOUD_REGION="${ALICLOUD_REGION:-us-east-1}"
ALICLOUD_SSH_KEY_NAME="${ALICLOUD_SSH_KEY_NAME:-capali-ssh}"
KUBERNETES_VERSION="${KUBERNETES_VERSION:-v1.34.3}"
CONTROL_PLANE_MACHINE_COUNT="${CONTROL_PLANE_MACHINE_COUNT:-1}"
WORKER_MACHINE_COUNT="${WORKER_MACHINE_COUNT:-1}"
ALICLOUD_CONTROL_PLANE_MACHINE_TYPE="${ALICLOUD_CONTROL_PLANE_MACHINE_TYPE:-ecs.c9i.xlarge}"
ALICLOUD_NODE_MACHINE_TYPE="${ALICLOUD_NODE_MACHINE_TYPE:-ecs.c9i.xlarge}"
ALICLOUD_IMAGE_ID="${ALICLOUD_IMAGE_ID:-ubuntu_24_04_x64_20G_alibase_20260213.vhd}"

# RAM role names for the cluster-template-ramrole.yaml template.
# Defaults follow the naming convention produced by clusteralicloudadm.
# Only required when TEMPLATE_PATH points to cluster-template-ramrole.yaml;
# ignored by the default cluster-template.yaml.
# Prerequisite: run `clusteralicloudadm bootstrap ram create-roles --cluster-name <name>` first
# (or `make build-clusteralicloudadm` then `bin/clusteralicloudadm bootstrap ram create-roles`).
ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME="${ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME:-${CLUSTER_NAME}-control-plane}"
ALICLOUD_NODE_RAM_ROLE_NAME="${ALICLOUD_NODE_RAM_ROLE_NAME:-${CLUSTER_NAME}-nodes}"

# Target RAM role ARN for cluster-template-roleidentity.yaml (AliCloudClusterRoleIdentity / STS AssumeRole).
# Required when TEMPLATE_PATH points to that file. Format: acs:ram::<AccountId>:role/<RoleName>
CAPALI_ASSUME_ROLE_ARN="${CAPALI_ASSUME_ROLE_ARN:-}"

# Seconds to sleep on the first control-plane node before kubeadm init (SLB RS propagation). 0 disables.
CAPALI_PRE_KUBEADM_SLB_WAIT_SECONDS="${CAPALI_PRE_KUBEADM_SLB_WAIT_SECONDS:-120}"

# Optional: poll after apply (or with --watch-only) until the Cluster Ready condition is True.
WATCH_INTERVAL_SECONDS="${WATCH_INTERVAL_SECONDS:-30}"
WATCH_TIMEOUT_SECONDS="${WATCH_TIMEOUT_SECONDS:-3600}"

# Node InternalIP patching: fallback for cases where the CCM (deployed via
# ClusterResourceSet) has not yet populated Node.status.addresses.  This can
# happen if the CCM image pull is slow or if ECS RAM role is not configured.
# Once the CCM DaemonSet is healthy, it will reconcile InternalIP itself.
# Set NODE_IP_PATCH_SKIP=1 to disable.
NODE_IP_PATCH_SKIP="${NODE_IP_PATCH_SKIP:-1}"

# clusterctl substitutes ${K8S_MINOR} and ${K8S_SEMVER} inside preKubeadmCommands (pkgs.k8s.io URLs, apt versions).
K8S_SEMVER="${KUBERNETES_VERSION#v}"
K8S_MINOR="v${K8S_SEMVER%.*}"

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

# Legacy env-var shim: KIND_CORP_CA_BUNDLE was used in earlier versions.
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
    echo "  --dry-run     Render + client dry-run only."
    echo "  --watch       After kubectl apply, poll until Cluster is Ready (or timeout)."
    echo "  --watch-only  Skip apply; only poll (existing Cluster must exist)."
    echo "Env: WATCH_INTERVAL_SECONDS (default ${WATCH_INTERVAL_SECONDS}), WATCH_TIMEOUT_SECONDS (default ${WATCH_TIMEOUT_SECONDS}),"
    echo "     NAMESPACE, CLUSTER_NAME, ..."
    echo "CNI: flannel is deployed automatically via ClusterResourceSet (defined in the cluster template)."
    echo "     NODE_IP_PATCH_SKIP=1 to disable node InternalIP patching (when CCM is deployed)."
    echo "Corporate CA: set CORP_CA_BUNDLE or place corp-ca-bundle.pem in repo root."
    echo "              Set CORP_CA_SKIP=1 to disable CA injection entirely."
    echo ""
    echo "AssumeRole template: TEMPLATE_PATH=.../cluster-template-roleidentity.yaml requires"
    echo "  CAPALI_ASSUME_ROLE_ARN=acs:ram::<AccountId>:role/<RoleName> (see README)."
    echo ""
    echo "For ACK managed clusters, use: hack/drill/deploy-workload-cluster-ack.sh"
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

# clusterctl substitutes template variables from the environment.
export CLUSTER_NAME NAMESPACE ALICLOUD_REGION ALICLOUD_SSH_KEY_NAME KUBERNETES_VERSION K8S_SEMVER K8S_MINOR
export CONTROL_PLANE_MACHINE_COUNT WORKER_MACHINE_COUNT
export ALICLOUD_CONTROL_PLANE_MACHINE_TYPE ALICLOUD_NODE_MACHINE_TYPE ALICLOUD_IMAGE_ID
export CAPALI_PRE_KUBEADM_SLB_WAIT_SECONDS
# RAM role names — used by cluster-template-ramrole.yaml; harmlessly ignored by the default template.
export ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME ALICLOUD_NODE_RAM_ROLE_NAME
# AliCloudClusterRoleIdentity template (cluster-template-roleidentity.yaml); ignored by other templates.
export CAPALI_ASSUME_ROLE_ARN

# The cloud-controller-manager (CCM) cloud-config requires base64-encoded AK/SK.
# Read them from the capali-manager-credentials secret so they don't need to be
# set separately by the user. The .data.* fields in the Secret are already base64.
if [ -z "${ALIBABA_CLOUD_ACCESS_KEY_ID_B64:-}" ]; then
  ALIBABA_CLOUD_ACCESS_KEY_ID_B64="$(kubectl get secret capali-manager-credentials \
    -n capali-system \
    -o jsonpath='{.data.accessKeyID}' 2>/dev/null || true)"
fi
if [ -z "${ALIBABA_CLOUD_ACCESS_KEY_SECRET_B64:-}" ]; then
  ALIBABA_CLOUD_ACCESS_KEY_SECRET_B64="$(kubectl get secret capali-manager-credentials \
    -n capali-system \
    -o jsonpath='{.data.accessKeySecret}' 2>/dev/null || true)"
fi
export ALIBABA_CLOUD_ACCESS_KEY_ID_B64 ALIBABA_CLOUD_ACCESS_KEY_SECRET_B64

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

# ---------------------------------------------------------------------------
# patch_node_internal_ips  KUBECONFIG_PATH
#
# Fallback for when the CCM (deployed via ClusterResourceSet) has not yet
# populated Node.status.addresses with InternalIP.  Resolves the private IP
# from AliCloud ECS DescribeInstances and patches the Node via kubectl proxy.
#
# Set NODE_IP_PATCH_SKIP=1 to disable.
# ---------------------------------------------------------------------------
patch_node_internal_ips() {
  local kc="$1"
  if [ "${NODE_IP_PATCH_SKIP}" = "1" ]; then
    return 0
  fi

  # Collect nodes that still have no InternalIP.
  local nodes_missing_ip
  nodes_missing_ip=$(kubectl --kubeconfig="${kc}" get nodes \
    -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.spec.providerID}{"\t"}{range .status.addresses[?(@.type=="InternalIP")]}{.address}{end}{"\n"}{end}' \
    2>/dev/null | awk -F'\t' '$3==""' || true)

  if [ -z "${nodes_missing_ip}" ]; then
    return 0
  fi

  echo "    Patching node InternalIP (no CCM detected)..."

  # Start a temporary kubectl proxy to reach the workload cluster API for status patches.
  local proxy_port=18001
  kubectl --kubeconfig="${kc}" proxy --port="${proxy_port}" &>/dev/null &
  local proxy_pid=$!
  sleep 2

  while IFS=$'\t' read -r node_name provider_id _; do
    [ -z "${node_name}" ] && continue
    # providerID format: alicloud://<zone>/<instanceId>
    local instance_id="${provider_id##*/}"
    if [ -z "${instance_id}" ]; then
      echo "      ${node_name}: no providerID, skipping." >&2
      continue
    fi

    # Fetch private IP from ECS.
    local node_ip
    node_ip=$(ALIBABA_CLOUD_ACCESS_KEY_ID="$(kubectl get secret capali-manager-credentials -n capali-system \
        -o jsonpath='{.data.accessKeyID}' 2>/dev/null | base64 -d || echo "")" \
      ALIBABA_CLOUD_ACCESS_KEY_SECRET="$(kubectl get secret capali-manager-credentials -n capali-system \
        -o jsonpath='{.data.accessKeySecret}' 2>/dev/null | base64 -d || echo "")" \
      aliyun ecs DescribeInstances \
        --RegionId "${ALICLOUD_REGION}" \
        --InstanceIds "[\"${instance_id}\"]" 2>/dev/null | \
      python3 -c "
import sys, json
d = json.load(sys.stdin)
for inst in d.get('Instances', {}).get('Instance', []):
    ips = inst.get('VpcAttributes', {}).get('PrivateIpAddress', {}).get('IpAddress', [])
    if ips: print(ips[0])
" 2>/dev/null || true)

    if [ -z "${node_ip}" ]; then
      echo "      ${node_name}: could not resolve IP from ECS, skipping." >&2
      continue
    fi

    echo "      ${node_name}: patching InternalIP=${node_ip}"
    curl -s -X PATCH \
      -H "Content-Type: application/json-patch+json" \
      "http://localhost:${proxy_port}/api/v1/nodes/${node_name}/status" \
      -d "[{\"op\":\"add\",\"path\":\"/status/addresses/-\",\"value\":{\"type\":\"InternalIP\",\"address\":\"${node_ip}\"}}]" \
      >/dev/null 2>&1 || echo "      WARNING: patch failed for ${node_name}" >&2
  done <<< "${nodes_missing_ip}"

  kill "${proxy_pid}" 2>/dev/null || true
  wait "${proxy_pid}" 2>/dev/null || true
}

# ---------------------------------------------------------------------------
# patch_node_provider_ids  KUBECONFIG_PATH
#
# Emergency fallback: kubelet should set Node.spec.providerID at registration time via
# --provider-id (written to /etc/default/kubelet from ECS instance metadata in preKubeadmCommands).
# Alibaba Cloud CCM does NOT write providerID — it only reads it to identify the ECS instance.
# CAPI matches Machine to Node by comparing Machine.spec.providerID with Node.spec.providerID.
#
# This function only triggers if the kubelet --provider-id approach fails (e.g. metadata
# service unreachable during bootstrap). It reads providerIDs from AliCloudMachine objects on
# the management cluster and patches the corresponding workload cluster Nodes.
#
# Set NODE_IP_PATCH_SKIP=1 to disable (reuses the same toggle as InternalIP).
# ---------------------------------------------------------------------------
patch_node_provider_ids() {
  local kc="$1"
  if [ "${NODE_IP_PATCH_SKIP}" = "1" ]; then
    return 0
  fi

  local nodes_missing_pid
  nodes_missing_pid=$(kubectl --kubeconfig="${kc}" get nodes \
    -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.spec.providerID}{"\n"}{end}' \
    2>/dev/null | awk -F'\t' '$2==""' || true)

  if [ -z "${nodes_missing_pid}" ]; then
    return 0
  fi

  echo "    Patching node providerID (CCM not running)..."

  while IFS=$'\t' read -r node_name _; do
    [ -z "${node_name}" ] && continue
    local machine_pid
    machine_pid=$(kubectl get machines -n "${NAMESPACE}" "${node_name}" \
      -o jsonpath='{.spec.providerID}' 2>/dev/null || echo "")
    if [ -z "${machine_pid}" ]; then
      echo "      ${node_name}: no matching Machine or providerID, skipping." >&2
      continue
    fi
    echo "      ${node_name}: setting providerID=${machine_pid}"
    kubectl --kubeconfig="${kc}" patch node "${node_name}" \
      -p "{\"spec\":{\"providerID\":\"${machine_pid}\"}}" 2>/dev/null \
      || echo "      WARNING: providerID patch failed for ${node_name}" >&2
  done <<< "${nodes_missing_pid}"
}

# Poll until Cluster status.conditions[Available]==True (CAPI v1beta2) or timeout.
watch_workload_cluster() {
  local deadline=$(( $(date +%s) + WATCH_TIMEOUT_SECONDS ))
  local kcp_name="${CLUSTER_NAME}-control-plane"
  local jp_available='{.status.conditions[?(@.type=="Available")].status}'
  local jp_init='{.status.conditions[?(@.type=="Initialized")].status}'
  local kubeconfig_patched=0
  local kubeconfig_endpoint_patched=0  # set once the patch included live endpoint chain CAs
  local wkc=""  # path to workload cluster kubeconfig temp file

  echo "==> Watching Cluster '${CLUSTER_NAME}' in namespace '${NAMESPACE}' (interval=${WATCH_INTERVAL_SECONDS}s, timeout=${WATCH_TIMEOUT_SECONDS}s)..."
  echo "    (first control plane: allow several minutes for cloud-init, SLB wait, packages, and kubeadm init)"

  while [ "$(date +%s)" -lt "${deadline}" ]; do
    echo "--- $(date -Iseconds) ---"
    if ! kubectl get cluster -n "${NAMESPACE}" "${CLUSTER_NAME}" &>/dev/null; then
      echo "ERROR: Cluster '${NAMESPACE}/${CLUSTER_NAME}' not found." >&2
      echo "Hint: CLUSTER_NAME defaults to drill-workload-cluster; override if needed (e.g. export CLUSTER_NAME=drill-workload-cluster)." >&2
      kubectl get clusters -A 2>/dev/null || true
      return 1
    fi
    kubectl get cluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o wide 2>/dev/null || true

    # Patch the kubeconfig Secret with the corporate CA as soon as it exists,
    # BEFORE waiting for KCP Initialized.  The CAPI clustercache needs the
    # corporate CA in certificate-authority-data to connect through a TLS
    # inspection proxy; without this, Initialized can never become True.
    #
    # We patch in two passes:
    #  Pass 1 (kubeconfig_patched=0): add bundle CAs as soon as the Secret
    #          appears, even if the API server is not yet reachable.
    #  Pass 2 (kubeconfig_endpoint_patched=0): re-patch once the endpoint is
    #          reachable so that _extract_untrust_cas_from_endpoint can add
    #          any "untrust" CA used by the TLS inspection proxy (these differ
    #          from the "trust" CAs in the bundle for some regions/proxies).
    if [ "${kubeconfig_patched}" -eq 0 ]; then
      if kubectl get secret -n "${NAMESPACE}" "${CLUSTER_NAME}-kubeconfig" &>/dev/null; then
        patch_kubeconfig_corp_ca "${NAMESPACE}" "${CLUSTER_NAME}-kubeconfig" && kubeconfig_patched=1
      fi
    elif [ "${kubeconfig_endpoint_patched}" -eq 0 ]; then
      # Re-patch now that the API server may be reachable; adds untrust CAs.
      patch_kubeconfig_corp_ca "${NAMESPACE}" "${CLUSTER_NAME}-kubeconfig" && kubeconfig_endpoint_patched=1
    fi

    if kubectl get kubeadmcontrolplane -n "${NAMESPACE}" "${kcp_name}" &>/dev/null; then
      kubectl get kubeadmcontrolplane -n "${NAMESPACE}" "${kcp_name}" -o wide 2>/dev/null || true
      local init_st fail_msg
      init_st=$(kubectl get kubeadmcontrolplane -n "${NAMESPACE}" "${kcp_name}" -o "jsonpath=${jp_init}" 2>/dev/null || echo "")
      fail_msg=$(kubectl get kubeadmcontrolplane -n "${NAMESPACE}" "${kcp_name}" -o jsonpath='{.status.failureMessage}' 2>/dev/null || echo "")
      echo "    KCP Initialized condition status: ${init_st:-<empty>}"
      if [ -n "${fail_msg}" ]; then
        echo "    KubeadmControlPlane failureMessage: ${fail_msg}" >&2
      fi

      if [ "${init_st}" = "True" ]; then
        # Write workload cluster kubeconfig to a temp file for subsequent kubectl calls.
        if [ -z "${wkc}" ] || [ ! -f "${wkc}" ]; then
          wkc="$(mktemp /tmp/drill-wkc-XXXXXX.yaml)"
          kubectl get secret -n "${NAMESPACE}" "${CLUSTER_NAME}-kubeconfig" \
            -o jsonpath='{.data.value}' 2>/dev/null | base64 -d > "${wkc}" 2>/dev/null || wkc=""
        fi

        # Patch node InternalIP (workaround when CCM is not yet running / not installed).
        # Runs every loop iteration: new nodes may join after the first run.
        if [ -n "${wkc}" ]; then
          patch_node_internal_ips "${wkc}"
        fi

        # Patch node providerID (workaround when CCM is not running / crashes).
        # Runs every loop iteration: worker nodes join after the control plane.
        if [ -n "${wkc}" ]; then
          patch_node_provider_ids "${wkc}"
        fi
      fi
    else
      echo "    (KubeadmControlPlane '${kcp_name}' not found yet)"
    fi
    kubectl get machines -n "${NAMESPACE}" -l "cluster.x-k8s.io/cluster-name=${CLUSTER_NAME}" -o wide 2>/dev/null || true
    kubectl get alicloudcluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o wide 2>/dev/null || true

    local avail
    avail=$(kubectl get cluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o "jsonpath=${jp_available}" 2>/dev/null || echo "")
    if [ "${avail}" = "True" ]; then
      echo "==> Cluster reports Available=True."
      kubectl get cluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o wide
      kubectl get machines -n "${NAMESPACE}" -l "cluster.x-k8s.io/cluster-name=${CLUSTER_NAME}" -o wide 2>/dev/null || true
      [ -n "${wkc}" ] && echo "    Workload kubeconfig: ${wkc}" || true
      return 0
    fi

    sleep "${WATCH_INTERVAL_SECONDS}"
  done

  [ -n "${wkc}" ] && rm -f "${wkc}" || true
  echo "ERROR: watch timed out after ${WATCH_TIMEOUT_SECONDS}s (Cluster Available not True)." >&2
  echo "Hints:" >&2
  echo "  kubectl describe kubeadmcontrolplane -n ${NAMESPACE} ${kcp_name}" >&2
  echo "  kubectl get machines -n ${NAMESPACE} -l cluster.x-k8s.io/cluster-name=${CLUSTER_NAME} -o yaml" >&2
  echo "  kubectl logs -n capi-kubeadm-bootstrap-system deploy/capi-kubeadm-bootstrap-controller-manager --tail=80" >&2
  return 1
}

require_command kubectl

if [ "${WATCH_ONLY}" -eq 1 ]; then
  watch_workload_cluster
  exit $?
fi

require_command clusterctl

if [ ! -f "${TEMPLATE_PATH}" ]; then
  echo "ERROR: cluster template not found: ${TEMPLATE_PATH}" >&2
  exit 1
fi

require_env ALICLOUD_REGION
require_env ALICLOUD_SSH_KEY_NAME

if [ "${DRY_RUN}" -eq 0 ]; then
  echo "==> Validating management cluster prerequisites..."
  kubectl get deployment capi-controller-manager -n capi-system >/dev/null
  kubectl get deployment capali-controller-manager -n capali-system >/dev/null

  echo "==> Ensuring namespace '${NAMESPACE}' exists..."
  kubectl create namespace "${NAMESPACE}" --dry-run=client -o yaml | kubectl apply -f -
else
  echo "==> Dry-run: skipping management cluster deployment checks and namespace apply."
fi

case "${TEMPLATE_PATH}" in
*cluster-template-roleidentity.yaml)
  if [ -z "${CAPALI_ASSUME_ROLE_ARN}" ]; then
    echo "ERROR: CAPALI_ASSUME_ROLE_ARN is required when TEMPLATE_PATH is cluster-template-roleidentity.yaml." >&2
    echo "  Example: export CAPALI_ASSUME_ROLE_ARN='acs:ram::<AccountId>:role/<RoleName>'" >&2
    exit 1
  fi
  ;;
esac

echo "==> Generating workload cluster manifest from template..."
echo "    CLUSTER_NAME=${CLUSTER_NAME}"
echo "    NAMESPACE=${NAMESPACE}"
echo "    ALICLOUD_REGION=${ALICLOUD_REGION}"
echo "    ALICLOUD_SSH_KEY_NAME=${ALICLOUD_SSH_KEY_NAME}"
echo "    KUBERNETES_VERSION=${KUBERNETES_VERSION}"
echo "    K8S_SEMVER=${K8S_SEMVER} K8S_MINOR=${K8S_MINOR}"
echo "    CONTROL_PLANE_MACHINE_COUNT=${CONTROL_PLANE_MACHINE_COUNT}"
echo "    WORKER_MACHINE_COUNT=${WORKER_MACHINE_COUNT}"
echo "    ALICLOUD_CONTROL_PLANE_MACHINE_TYPE=${ALICLOUD_CONTROL_PLANE_MACHINE_TYPE}"
echo "    ALICLOUD_NODE_MACHINE_TYPE=${ALICLOUD_NODE_MACHINE_TYPE}"
echo "    ALICLOUD_IMAGE_ID=${ALICLOUD_IMAGE_ID:-<unset, image lookup>}"
echo "    CAPALI_PRE_KUBEADM_SLB_WAIT_SECONDS=${CAPALI_PRE_KUBEADM_SLB_WAIT_SECONDS}"
echo "    NODE_IP_PATCH_SKIP=${NODE_IP_PATCH_SKIP}"
echo "    ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME=${ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME} (ramrole template only)"
echo "    ALICLOUD_NODE_RAM_ROLE_NAME=${ALICLOUD_NODE_RAM_ROLE_NAME} (ramrole template only)"
echo "    CAPALI_ASSUME_ROLE_ARN=${CAPALI_ASSUME_ROLE_ARN:-<unset>} (cluster-template-roleidentity.yaml only)"

if [ "${DRY_RUN}" -eq 1 ]; then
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
  if kubectl get crd alicloudclusters.infrastructure.cluster.x-k8s.io >/dev/null 2>&1; then
    kubectl apply --dry-run=client -f "${tmp_yaml}"
    echo "==> Dry-run OK (clusterctl + kubectl client dry-run; nothing applied)."
  else
    echo "==> Dry-run OK (clusterctl rendered template; kubectl dry-run skipped — CAPALI CRDs not on current cluster)."
  fi
  exit 0
fi

clusterctl generate cluster "${CLUSTER_NAME}" \
  --target-namespace "${NAMESPACE}" \
  --kubernetes-version "${KUBERNETES_VERSION}" \
  --control-plane-machine-count "${CONTROL_PLANE_MACHINE_COUNT}" \
  --worker-machine-count "${WORKER_MACHINE_COUNT}" \
  --from "${TEMPLATE_PATH}" | kubectl apply -f -

echo "==> Workload cluster manifest applied."
echo "--- Cluster API resources ---"
kubectl get cluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o wide
kubectl get kubeadmcontrolplane -n "${NAMESPACE}" "${CLUSTER_NAME}-control-plane" -o wide
kubectl get machinedeployment -n "${NAMESPACE}" "${CLUSTER_NAME}-md-0" -o wide

echo
echo "--- CAPALI resources ---"
kubectl get alicloudcluster -n "${NAMESPACE}" "${CLUSTER_NAME}" -o wide
kubectl get alicloudmachinetemplate -n "${NAMESPACE}" "${CLUSTER_NAME}-control-plane" -o wide
kubectl get alicloudmachinetemplate -n "${NAMESPACE}" "${CLUSTER_NAME}-md-0" -o wide

echo
if [ "${WATCH_AFTER_APPLY}" -eq 1 ]; then
  watch_workload_cluster
  echo
fi

echo "==> Next step:"
echo "    NAMESPACE=${NAMESPACE} CLUSTER_NAME=${CLUSTER_NAME} ./hack/drill/verify-cluster.sh"
echo "    Re-check without applying: NAMESPACE=${NAMESPACE} CLUSTER_NAME=${CLUSTER_NAME} ${0} --watch-only"
