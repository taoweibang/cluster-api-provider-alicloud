#!/usr/bin/env bash
# hack/drill/corp-ca.sh — Corporate / MITM CA helper library
#
# Source this file from other drill scripts; do NOT execute directly.
#
# Overview
# --------
# When the management cluster runs behind a corporate TLS-inspection proxy
# (e.g. SSLFWD), outbound HTTPS connections—including CAPI
# clustercache connections to the workload cluster API server—receive
# certificates signed by a corporate intermediate CA instead of the
# kubeadm-generated Kubernetes CA.  Two complementary fixes are needed:
#
#   1. inject_corp_ca_into_capi_controllers
#      Creates a ConfigMap with the CA bundle in each CAPI/CAPALI controller
#      namespace and patches the Deployment to mount it and set SSL_CERT_FILE.
#      Called from create-kind-cluster.sh.
#
#   2. patch_kubeconfig_corp_ca
#      Merges the corporate CA into the <cluster>-kubeconfig Secret so that
#      CAPI clustercache trusts the TLS certificate presented by the workload
#      API server's SLB VIP.
#      Called from deploy-workload-cluster.sh once KCP Initialized==True.
#
# Configuration
# -------------
# All tuning is done via environment variables — set them before sourcing
# this file or export them in hack/drill/corp-ca.env (see .example file).
# No sensitive data (PEM content, secrets) ever goes into this file.
#
#   CORP_CA_BUNDLE      Path to the PEM bundle file.
#                       Default: ${REPO_ROOT}/corp-ca-bundle.pem
#                       Fallback: ${REPO_ROOT}/sslfwd-trust-bundle.pem  (legacy name)
#                       When unset or file missing all functions are no-ops.
#                       Include BOTH "trust" and "untrust" proxy CAs in this
#                       bundle — some proxies use a separate "untrust" CA for
#                       unknown destinations (like the workload cluster SLB).
#                       patch_kubeconfig_corp_ca will also attempt to extract
#                       missing CAs from the live TLS chain automatically.
#
#   CORP_CA_SKIP        Set to any non-empty value to disable all CA injection
#                       without changing other env vars.  Useful for CI or
#                       networks without TLS inspection.
#
#   CORP_CA_CONFIGMAP   Name of the ConfigMap created per namespace.
#                       Default: corp-ca-bundle
#
#   CORP_CA_MOUNT_PATH  Path inside controller containers where the PEM is
#                       mounted.
#                       Default: /etc/ssl/certs/corp-ca-bundle.pem
#
# Security notes
# --------------
# - The PEM bundle path is resolved from the environment; never hard-code
#   secrets or key material here.
# - Add corp-ca-bundle.pem (and your local bundle filename) to .gitignore so
#   the certificate chain is not committed to the repository.
# - If your bundle contains private CA keys, treat it like any other secret.

# ---------------------------------------------------------------------------
# Internal: resolve the effective bundle path (CORP_CA_BUNDLE, then legacy
# sslfwd-trust-bundle.pem).  Sets _CORP_CA_RESOLVED and returns 0 if a
# readable file is found, 1 otherwise.
# ---------------------------------------------------------------------------
_corp_ca_resolve() {
  if [ -n "${CORP_CA_SKIP:-}" ]; then
    return 1
  fi

  # Primary location: explicit env var
  if [ -n "${CORP_CA_BUNDLE:-}" ]; then
    if [ -f "${CORP_CA_BUNDLE}" ]; then
      _CORP_CA_RESOLVED="${CORP_CA_BUNDLE}"
      return 0
    else
      echo "WARNING: CORP_CA_BUNDLE is set but file not found: ${CORP_CA_BUNDLE}" >&2
      return 1
    fi
  fi

  # Fallback 1: conventional name in repo root
  local _repo_root="${REPO_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)}"
  local _primary="${_repo_root}/corp-ca-bundle.pem"
  if [ -f "${_primary}" ]; then
    _CORP_CA_RESOLVED="${_primary}"
    return 0
  fi

  # Fallback 2: legacy sslfwd name (backward-compat)
  local _legacy="${_repo_root}/sslfwd-trust-bundle.pem"
  if [ -f "${_legacy}" ]; then
    _CORP_CA_RESOLVED="${_legacy}"
    return 0
  fi

  return 1
}

# ---------------------------------------------------------------------------
# inject_corp_ca_into_capi_controllers
#
# For each CAPI/CAPALI controller Deployment:
#   1. Creates/updates a ConfigMap named ${CORP_CA_CONFIGMAP} in that namespace.
#   2. Mounts the ConfigMap into the first container at ${CORP_CA_MOUNT_PATH}.
#   3. Sets SSL_CERT_FILE to the mount path (Go TLS stack respects this).
#
# Idempotent: skips individual deployments that already have the volume.
# Waits for rollout completion for each patched deployment.
# ---------------------------------------------------------------------------
inject_corp_ca_into_capi_controllers() {
  local _resolved
  if ! _corp_ca_resolve; then
    echo "==> Skipping CAPI controller CA injection (CORP_CA_SKIP set or bundle not found)."
    return 0
  fi
  _resolved="${_CORP_CA_RESOLVED}"

  local _cm="${CORP_CA_CONFIGMAP:-corp-ca-bundle}"
  local _mount="${CORP_CA_MOUNT_PATH:-/etc/ssl/certs/corp-ca-bundle.pem}"

  echo "==> Injecting corporate CA into CAPI/CAPALI controllers (bundle: ${_resolved})..."

  local -a _ns_deployments=(
    "capi-system:capi-controller-manager"
    "capi-kubeadm-bootstrap-system:capi-kubeadm-bootstrap-controller-manager"
    "capi-kubeadm-control-plane-system:capi-kubeadm-control-plane-controller-manager"
    "caaph-system:caaph-controller-manager"
    "capali-system:capali-controller-manager"
  )

  local _corp_ca_pem
  _corp_ca_pem="$(cat "${_resolved}")"

  local _entry _ns _deploy
  local -a _needs_rollout=()

  for _entry in "${_ns_deployments[@]}"; do
    _ns="${_entry%%:*}"
    _deploy="${_entry##*:}"

    if ! kubectl get deployment "${_deploy}" -n "${_ns}" >/dev/null 2>&1; then
      echo "    Skipping '${_ns}/${_deploy}' (not found — will be patched on next call if deployed)."
      continue
    fi

    echo "    Patching '${_ns}/${_deploy}'..."

    # 1. Create / update ConfigMap (dry-run + apply = idempotent).
    # Capture the apply output to detect whether the ConfigMap actually changed.
    local _cm_result
    _cm_result=$(kubectl create configmap "${_cm}" \
      -n "${_ns}" \
      --from-literal=corp-ca-bundle.pem="${_corp_ca_pem}" \
      --dry-run=client -o yaml | kubectl apply -f - 2>&1)
    echo "      ConfigMap: ${_cm_result}"

    # 2. Skip deployment JSON-patch if the volume is already present (idempotent).
    local _already
    _already=$(kubectl get deployment "${_deploy}" -n "${_ns}" \
      -o "jsonpath={.spec.template.spec.volumes[?(@.name==\"${_cm}\")].name}" 2>/dev/null || true)
    if [ "${_already}" = "${_cm}" ]; then
      echo "      Volume already present."
      # If the ConfigMap content was updated (not just "unchanged"), we still need
      # to restart the pod so it picks up the new CA bundle from the mounted volume.
      if echo "${_cm_result}" | grep -qv "unchanged"; then
        echo "      ConfigMap changed — queuing rollout restart to pick up new CAs."
        _needs_rollout+=("${_ns}:${_deploy}")
      fi
      continue
    fi

    # 3. JSON-patch: add volume, volumeMount, and SSL_CERT_FILE env.
    kubectl patch deployment "${_deploy}" -n "${_ns}" --type=json -p "$(
      cat <<JSONPATCH
[
  {
    "op": "add",
    "path": "/spec/template/spec/volumes/-",
    "value": {
      "name": "${_cm}",
      "configMap": {
        "name": "${_cm}",
        "items": [{"key": "corp-ca-bundle.pem", "path": "corp-ca-bundle.pem"}]
      }
    }
  },
  {
    "op": "add",
    "path": "/spec/template/spec/containers/0/volumeMounts/-",
    "value": {
      "name": "${_cm}",
      "mountPath": "${_mount}",
      "subPath": "corp-ca-bundle.pem",
      "readOnly": true
    }
  },
  {
    "op": "add",
    "path": "/spec/template/spec/containers/0/env/-",
    "value": {
      "name": "SSL_CERT_FILE",
      "value": "${_mount}"
    }
  }
]
JSONPATCH
    )"
    _needs_rollout+=("${_ns}:${_deploy}")
  done

  # Rollout restart for all deployments that had a new patch or a ConfigMap update.
  if [ "${#_needs_rollout[@]}" -gt 0 ]; then
    echo "==> Rolling out updated CA bundle to controllers..."
    for _entry in "${_needs_rollout[@]}"; do
      _ns="${_entry%%:*}"
      _deploy="${_entry##*:}"
      kubectl rollout restart "deployment/${_deploy}" -n "${_ns}" 2>/dev/null || true
    done
    echo "==> Waiting for controller rollouts..."
    for _entry in "${_needs_rollout[@]}"; do
      _ns="${_entry%%:*}"
      _deploy="${_entry##*:}"
      kubectl rollout status "deployment/${_deploy}" -n "${_ns}" --timeout=120s 2>/dev/null || \
        echo "      WARNING: rollout timeout for ${_ns}/${_deploy}"
    done
  else
    echo "==> Waiting for controller rollouts..."
    for _entry in "${_ns_deployments[@]}"; do
      _ns="${_entry%%:*}"
      _deploy="${_entry##*:}"
      if kubectl get deployment "${_deploy}" -n "${_ns}" >/dev/null 2>&1; then
        kubectl rollout status "deployment/${_deploy}" -n "${_ns}" --timeout=120s 2>/dev/null || \
          echo "      WARNING: rollout timeout for ${_ns}/${_deploy}"
      fi
    done
  fi
  echo "    CAPI/CAPALI controller CA injection complete."
}

# ---------------------------------------------------------------------------
# patch_kubeconfig_corp_ca  NAMESPACE  SECRET_NAME
#
# Reads the named kubeconfig Secret (.data.value), appends the corporate CA
# bundle to the certificate-authority-data of the first cluster entry, and
# writes the result back.  Idempotent: no-op when the bundle is already
# present in the CA data.
#
# Args (positional, optional — falls back to env vars):
#   $1  namespace   (default: ${NAMESPACE:-default})
#   $2  secret name (default: ${CLUSTER_NAME:-drill-cluster}-kubeconfig)
# ---------------------------------------------------------------------------
patch_kubeconfig_corp_ca() {
  local _ns="${1:-${NAMESPACE:-default}}"
  local _secret="${2:-${CLUSTER_NAME:-drill-cluster}-kubeconfig}"

  local _resolved
  if ! _corp_ca_resolve; then
    echo "    Skipping kubeconfig CA patch (CORP_CA_SKIP set or bundle not found)."
    return 0
  fi
  _resolved="${_CORP_CA_RESOLVED}"

  if ! kubectl get secret -n "${_ns}" "${_secret}" &>/dev/null; then
    echo "    Kubeconfig secret '${_ns}/${_secret}' not found yet; will retry later."
    return 1
  fi

  # Also collect untrust CAs from the TLS chain if the workload cluster endpoint is reachable.
  # Corporate proxies may use separate "untrust" CAs for unknown destinations.
  local _extra_ca=""
  _extra_ca=$(_extract_untrust_cas_from_endpoint "${_ns}" "${_secret}" "${_resolved}")

  echo "    Patching '${_ns}/${_secret}' to include corporate CA bundle..."
  python3 - "${_resolved}" "${_ns}" "${_secret}" "${_extra_ca}" << 'PYEOF'
import sys, json, base64, subprocess, yaml, re

corp_ca_file, namespace, secret_name = sys.argv[1], sys.argv[2], sys.argv[3]
extra_ca = sys.argv[4] if len(sys.argv) > 4 else ""

with open(corp_ca_file) as f:
    corp_ca = f.read()

if extra_ca.strip():
    corp_ca = corp_ca.rstrip('\n') + '\n' + extra_ca

result = subprocess.run(
    ['kubectl', 'get', 'secret', '-n', namespace, secret_name,
     '-o', 'jsonpath={.data.value}'],
    capture_output=True, text=True)
if result.returncode != 0:
    print(f"  skip: secret not readable: {result.stderr.strip()}", file=sys.stderr)
    sys.exit(0)

kc_raw = base64.b64decode(result.stdout).decode()
kc = yaml.safe_load(kc_raw)

existing_ca_b64 = kc['clusters'][0]['cluster']['certificate-authority-data']
existing_ca = base64.b64decode(existing_ca_b64).decode()

certs_to_add = re.findall(
    r'(-----BEGIN CERTIFICATE-----.*?-----END CERTIFICATE-----)',
    corp_ca, re.DOTALL)
added = 0
for cert in certs_to_add:
    if cert.strip() not in existing_ca:
        existing_ca = existing_ca.rstrip('\n') + '\n' + cert + '\n'
        added += 1

if added == 0:
    print(f"  {namespace}/{secret_name}: already contains all corporate CAs, skipping.")
    sys.exit(0)

kc['clusters'][0]['cluster']['certificate-authority-data'] = (
    base64.b64encode(existing_ca.encode()).decode()
)

new_kc_b64 = base64.b64encode(yaml.dump(kc).encode()).decode()
patch = subprocess.run(
    ['kubectl', 'patch', 'secret', '-n', namespace, secret_name,
     '-p', json.dumps({'data': {'value': new_kc_b64}})],
    capture_output=True, text=True)
if patch.returncode == 0:
    print(f"  patched {namespace}/{secret_name} with {added} corporate CA cert(s).")
else:
    print(f"  patch failed: {patch.stderr.strip()}", file=sys.stderr)
    sys.exit(1)
PYEOF
}

# ---------------------------------------------------------------------------
# _extract_untrust_cas_from_endpoint  NAMESPACE  SECRET_NAME  BUNDLE_FILE
#
# Probes the workload cluster API endpoint via openssl and extracts CA
# certificates from the TLS chain that are NOT already in the bundle file.
# Corporate TLS inspection proxies may use "untrust" CAs for unknown
# destinations; these must be included for the CAPI clustercache to connect.
#
# Outputs PEM-encoded CA certs to stdout (empty if none found or on error).
# ---------------------------------------------------------------------------
_extract_untrust_cas_from_endpoint() {
  local _ns="$1" _secret="$2" _bundle="$3"

  local _endpoint
  _endpoint=$(kubectl get secret -n "${_ns}" "${_secret}" \
    -o jsonpath='{.data.value}' 2>/dev/null | base64 -d 2>/dev/null | \
    python3 -c "import sys,yaml; kc=yaml.safe_load(sys.stdin); print(kc['clusters'][0]['cluster']['server'])" 2>/dev/null || echo "")
  if [ -z "${_endpoint}" ]; then
    return 0
  fi

  local _host _port
  _host=$(echo "${_endpoint}" | python3 -c "import sys; from urllib.parse import urlparse; u=urlparse(sys.stdin.read().strip()); print(u.hostname or '')" 2>/dev/null || echo "")
  _port=$(echo "${_endpoint}" | python3 -c "import sys; from urllib.parse import urlparse; u=urlparse(sys.stdin.read().strip()); print(u.port or 6443)" 2>/dev/null || echo "6443")
  if [ -z "${_host}" ]; then
    return 0
  fi

  local _chain
  _chain=$(echo | timeout 10 openssl s_client -connect "${_host}:${_port}" -showcerts 2>/dev/null || true)
  if [ -z "${_chain}" ]; then
    return 0
  fi

  python3 - "${_bundle}" <<CHAINEOF
import sys, re
bundle_file = sys.argv[1]
with open(bundle_file) as f:
    bundle = f.read()
chain = """${_chain}"""
certs = re.findall(r'(-----BEGIN CERTIFICATE-----.*?-----END CERTIFICATE-----)', chain, re.DOTALL)
for cert in certs:
    if cert.strip() not in bundle:
        print(cert)
CHAINEOF
}

# ---------------------------------------------------------------------------
# install_corp_ca_on_kind_nodes
#
# Copies the CA bundle into each Kind node container's trust store and runs
# update-ca-certificates.  Useful when the Kind node itself needs to pull
# images from registries behind TLS inspection.
#
# Args: none (uses KIND_CLUSTER_NAME from env, default: capali-test)
# ---------------------------------------------------------------------------
install_corp_ca_on_kind_nodes() {
  local _resolved
  if ! _corp_ca_resolve; then
    echo "==> Skipping Kind node corporate CA (CORP_CA_SKIP set or bundle not found)."
    return 0
  fi
  _resolved="${_CORP_CA_RESOLVED}"

  local _cluster="${KIND_CLUSTER_NAME:-capali-test}"
  echo "==> Installing corporate CA on Kind nodes (bundle: ${_resolved})..."

  local _node
  while IFS= read -r _node; do
    [ -z "${_node}" ] && continue
    echo "    Updating trust store in container '${_node}'..."
    docker exec "${_node}" install -d /usr/local/share/ca-certificates
    docker cp "${_resolved}" "${_node}:/usr/local/share/ca-certificates/corp-ca-bundle.crt"
    docker exec "${_node}" bash -ec '
      command -v update-ca-certificates >/dev/null 2>&1 || {
        echo "ERROR: update-ca-certificates not found" >&2; exit 1; }
      update-ca-certificates
      if command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet containerd 2>/dev/null; then
        systemctl restart containerd
      fi
    '
  done < <(kind get nodes --name "${_cluster}")
  echo "    Kind node CA update complete."
}
