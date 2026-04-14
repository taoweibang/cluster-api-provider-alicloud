#!/usr/bin/env bash
# Install CAPALI README "Prerequisites" tooling on Ubuntu 24.04 (noble).
# Tools: Go 1.24+, Kind v0.20+, kubectl v1.28+, clusterctl v1.11+ (CAPI v1beta2 contract), Docker 20.10+, kustomize v5+.
#
# Usage:
#   sudo ./hack/install-prerequisites-ubuntu24.sh
#
# Optional overrides (examples):
#   GO_VERSION=1.24.0 KIND_VERSION=v0.27.0 KUBECTL_MINOR=31 CLUSTERCTL_VERSION=v1.11.4 KUSTOMIZE_VERSION=v5.6.0 sudo -E ./hack/install-prerequisites-ubuntu24.sh
#
# After Docker install, log out and back in (or `newgrp docker`) if you want to use Docker without sudo.

set -euo pipefail

require_root() {
  if [[ "${EUID}" -ne 0 ]]; then
    echo "Run as root, e.g.: sudo $0" >&2
    exit 1
  fi
}

require_root

GO_VERSION="${GO_VERSION:-1.24.0}"
KIND_VERSION="${KIND_VERSION:-v0.27.0}"
# Kubernetes packages use minor stream (e.g. 31 -> pkgs.k8s.io ... v1.31)
KUBECTL_MINOR="${KUBECTL_MINOR:-31}"
CLUSTERCTL_VERSION="${CLUSTERCTL_VERSION:-v1.11.4}"
KUSTOMIZE_VERSION="${KUSTOMIZE_VERSION:-v5.6.0}"

if [[ -f /etc/os-release ]]; then
  # shellcheck source=/dev/null
  . /etc/os-release
  if [[ "${ID:-}" != "ubuntu" ]] || [[ "${VERSION_ID:-}" != "24.04" ]]; then
    echo "Warning: this script is intended for Ubuntu 24.04; detected ${PRETTY_NAME:-unknown}. Continuing anyway." >&2
  fi
else
  echo "Warning: /etc/os-release not found; continuing." >&2
fi

ARCH="$(dpkg --print-architecture)"
case "${ARCH}" in
amd64 | arm64) ;;
*)
  echo "Unsupported dpkg architecture: ${ARCH} (expected amd64 or arm64)" >&2
  exit 1
  ;;
esac

GO_ARCH="${ARCH}"
# Go tarballs use "amd64" and "arm64" — matches dpkg for these two.

echo "==> apt: base packages"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq ca-certificates curl gnupg lsb-release

echo "==> Docker Engine (official repo)"
install -m 0755 -d /etc/apt/keyrings
if [[ ! -f /etc/apt/keyrings/docker.asc ]]; then
  curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
  chmod a+r /etc/apt/keyrings/docker.asc
fi
echo "deb [arch=${ARCH} signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu ${VERSION_CODENAME:-noble} stable" \
  >/etc/apt/sources.list.d/docker.list
apt-get update -qq
apt-get install -y -qq docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin

echo "==> kubectl (pkgs.k8s.io, v1.${KUBECTL_MINOR})"
install -m 0755 -d /etc/apt/keyrings
if [[ ! -f /etc/apt/keyrings/kubernetes-apt-keyring.gpg ]]; then
  curl -fsSL "https://pkgs.k8s.io/core:/stable:/v1.${KUBECTL_MINOR}/deb/Release.key" | gpg --dearmor -o /etc/apt/keyrings/kubernetes-apt-keyring.gpg
  chmod a+r /etc/apt/keyrings/kubernetes-apt-keyring.gpg
fi
echo "deb [signed-by=/etc/apt/keyrings/kubernetes-apt-keyring.gpg] https://pkgs.k8s.io/core:/stable:/v1.${KUBECTL_MINOR}/deb/ /" \
  >/etc/apt/sources.list.d/kubernetes.list
apt-get update -qq
apt-get install -y -qq kubectl

echo "==> Go ${GO_VERSION} -> /usr/local/go"
GO_TAR="go${GO_VERSION}.linux-${GO_ARCH}.tar.gz"
TMPDIR="$(mktemp -d)"
trap 'rm -rf "${TMPDIR}"' EXIT
curl -fsSL "https://go.dev/dl/${GO_TAR}" -o "${TMPDIR}/${GO_TAR}"
rm -rf /usr/local/go
tar -C /usr/local -xzf "${TMPDIR}/${GO_TAR}"
if [[ ! -f /etc/profile.d/capali-go-path.sh ]]; then
  printf '%s\n' 'export PATH=/usr/local/go/bin:$PATH' >/etc/profile.d/capali-go-path.sh
  chmod 0644 /etc/profile.d/capali-go-path.sh
fi

echo "==> kind ${KIND_VERSION}"
curl -fsSL "https://kind.sigs.k8s.io/dl/${KIND_VERSION}/kind-linux-${GO_ARCH}" -o /usr/local/bin/kind
chmod +x /usr/local/bin/kind

echo "==> clusterctl ${CLUSTERCTL_VERSION}"
curl -fsSL "https://github.com/kubernetes-sigs/cluster-api/releases/download/${CLUSTERCTL_VERSION}/clusterctl-linux-${GO_ARCH}" -o /usr/local/bin/clusterctl
chmod +x /usr/local/bin/clusterctl

echo "==> kustomize ${KUSTOMIZE_VERSION}"
# Release asset path uses "kustomize/vX.Y.Z" as the tag folder name.
KUSTOMIZE_TAG_PATH="kustomize%2F${KUSTOMIZE_VERSION}"
KUSTOMIZE_TAR="kustomize_${KUSTOMIZE_VERSION}_linux_${GO_ARCH}.tar.gz"
curl -fsSL "https://github.com/kubernetes-sigs/kustomize/releases/download/${KUSTOMIZE_TAG_PATH}/${KUSTOMIZE_TAR}" -o "${TMPDIR}/${KUSTOMIZE_TAR}"
tar -C /usr/local/bin -xzf "${TMPDIR}/${KUSTOMIZE_TAR}"

export PATH="/usr/local/go/bin:${PATH}"

echo ""
echo "Installed versions:"
docker --version
kubectl version --client -o yaml 2>/dev/null | head -n 5 || kubectl version --client
/usr/local/go/bin/go version
kind --version
clusterctl version
kustomize version

echo ""
echo "Done. Open a new shell (or: source /etc/profile.d/capali-go-path.sh) so PATH includes /usr/local/go/bin."
echo "To use Docker without sudo, add your user to the docker group, then re-login (or run: newgrp docker):"
if [[ -n "${SUDO_USER:-}" ]]; then
  echo "  usermod -aG docker ${SUDO_USER}"
else
  echo "  usermod -aG docker <username>"
fi
