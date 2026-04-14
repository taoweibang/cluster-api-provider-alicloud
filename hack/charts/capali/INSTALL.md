# CAPALI Helm Chart Installation Guide

This guide walks you through deploying Cluster API Provider for Alibaba Cloud (CAPALI)
using the Helm chart with the [Cluster API Operator](https://kubernetes-sigs.github.io/cluster-api-operator)
as a dependency. The approach mirrors the
[CAPA Quick Start (Operator)](https://cluster-api-aws.sigs.k8s.io/quick-start-operator) workflow.

## Prerequisites

- A running Kubernetes cluster (e.g. Kind, EKS, ACK, or any conformant cluster).
- [kubectl](https://kubernetes.io/docs/tasks/tools/install-kubectl/) installed and configured.
- [Helm 3](https://helm.sh/docs/intro/install/) installed.
- [clusterctl](https://cluster-api.sigs.k8s.io/user/quick-start#install-clusterctl) installed (for generating workload cluster manifests).
- An Alibaba Cloud account with an AccessKey ID and AccessKey Secret.

## Step 1 — Configure Alibaba Cloud Credentials

The Cluster API Operator uses Kubernetes Secrets (not shell environment variables)
to store cloud provider credentials.

Create the credentials secret in the target namespace:

```bash
export CREDENTIALS_SECRET_NAME="capali-manager-credentials"
export CREDENTIALS_SECRET_NAMESPACE="capali-system"

kubectl create namespace "${CREDENTIALS_SECRET_NAMESPACE}" --dry-run=client -o yaml | kubectl apply -f -

kubectl create secret generic "${CREDENTIALS_SECRET_NAME}" \
  --from-literal=accessKeyID="${ALIBABA_CLOUD_ACCESS_KEY_ID}" \
  --from-literal=accessKeySecret="${ALIBABA_CLOUD_ACCESS_KEY_SECRET}" \
  --namespace "${CREDENTIALS_SECRET_NAMESPACE}"
```

Alternatively, you can let the Helm chart create the secret by setting
`credentials.create=true` (see Step 3).

## Step 2 — Install cert-manager

cert-manager is required for webhook TLS certificate management.
Skip this step if cert-manager is already installed on your cluster.

```bash
helm repo add jetstack https://charts.jetstack.io --force-update
helm repo update

helm install cert-manager jetstack/cert-manager \
  --namespace cert-manager \
  --create-namespace \
  --set installCRDs=true
```

Verify cert-manager is ready:

```bash
kubectl wait --for=condition=Available deployment/cert-manager -n cert-manager --timeout=120s
kubectl wait --for=condition=Available deployment/cert-manager-webhook -n cert-manager --timeout=120s
```

## Step 3 — Install CAPALI with Cluster API Operator

The chart includes the `cluster-api-operator` as a dependency. When installed, it
automatically provisions:
- **CoreProvider** (`cluster-api`)
- **BootstrapProvider** (`kubeadm`)
- **ControlPlaneProvider** (`kubeadm`)
- **InfrastructureProvider** (`alicloud`) — the CAPALI controller

### Option A: Using pre-created credentials secret (recommended)

```bash
helm dependency update hack/charts/capali

helm install capali hack/charts/capali \
  --create-namespace \
  --namespace capali-system \
  --wait --timeout 180s
```

### Option B: Let Helm create the credentials secret

```bash
helm dependency update hack/charts/capali

helm install capali hack/charts/capali \
  --create-namespace \
  --namespace capali-system \
  --set credentials.create=true \
  --set credentials.accessKeyID="${ALIBABA_CLOUD_ACCESS_KEY_ID}" \
  --set credentials.accessKeySecret="${ALIBABA_CLOUD_ACCESS_KEY_SECRET}" \
  --wait --timeout 180s
```

### Option C: Disable the operator subchart (CAPALI only)

If you already have Cluster API core providers installed (e.g. via `clusterctl init`),
you can disable the operator subchart and deploy only the CAPALI controller:

```bash
helm install capali hack/charts/capali \
  --create-namespace \
  --namespace capali-system \
  --set capi-operator.enabled=false \
  --wait --timeout 180s
```

## Step 4 — Verify Installation

Check that all components are running:

```bash
# Cluster API Operator + CAPALI controller (both run in the release namespace)
kubectl get pods -n capali-system

# Cluster API core providers (created by the operator in their own namespaces)
kubectl get pods -n capi-system
kubectl get pods -n capi-kubeadm-bootstrap-system
kubectl get pods -n capi-kubeadm-control-plane-system

# Verify CAPALI CRDs are installed
kubectl get crds | grep alicloud

# Check provider status via the operator
kubectl get coreproviders,bootstrapproviders,controlplaneproviders,infrastructureproviders -A
```

Expected output should show:
- `capali-capi-operator-*` and `capali-controller-manager-*` pods running in `capali-system`
- `capi-controller-manager-*` in `capi-system`
- `capi-kubeadm-bootstrap-controller-manager-*` in `capi-kubeadm-bootstrap-system`
- `capi-kubeadm-control-plane-controller-manager-*` in `capi-kubeadm-control-plane-system`
- CAPALI CRDs: `alicloudclusters`, `alicloudmachines`, `alicloudmachinetemplates`, etc.

## Step 5 — Deploy a Workload Cluster

CAPALI is not yet registered in the official clusterctl provider list, so
`--infrastructure alicloud` is not supported. Use `--from <template>` to point
clusterctl at a local template file instead.

### Self-Managed Cluster (KubeadmControlPlane + ECS)

Set the required environment variables and generate the cluster manifest.
If you use `AliCloudClusterRoleIdentity` (AssumeRole), set
`CAPALI_ASSUME_ROLE_ARN` and use the `cluster-template-roleidentity.yaml`
template.

```bash
export CLUSTER_NAME="my-cluster"
export ALICLOUD_REGION="us-east-1"
export KUBERNETES_VERSION="v1.34.3"
export ALICLOUD_SSH_KEY_NAME="capali-ssh"
export ALICLOUD_CONTROL_PLANE_MACHINE_TYPE="ecs.c9i.xlarge"
export ALICLOUD_NODE_MACHINE_TYPE="ecs.c9i.xlarge"
export ALICLOUD_IMAGE_ID="ubuntu_24_04_x64_20G_alibase_20260213.vhd"
export CONTROL_PLANE_MACHINE_COUNT=1
export WORKER_MACHINE_COUNT=1
export CAPALI_PRE_KUBEADM_SLB_WAIT_SECONDS=120

# For AssumeRole identity (recommended for production):
export CAPALI_ASSUME_ROLE_ARN="acs:ram::<AccountId>:role/<RoleName>"
export ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME="${CLUSTER_NAME}-control-plane"
export ALICLOUD_NODE_RAM_ROLE_NAME="${CLUSTER_NAME}-nodes"
export K8S_MINOR="v1.34"

# Choose the template matching your identity mode:
#   Controller identity:  templates/cluster-template.yaml
#   AssumeRole identity:  templates/cluster-template-roleidentity-argocd.yaml
TEMPLATE_PATH="templates/cluster-template-roleidentity-argocd.yaml"

clusterctl generate cluster "${CLUSTER_NAME}" \
  --kubernetes-version "${KUBERNETES_VERSION}" \
  --control-plane-machine-count "${CONTROL_PLANE_MACHINE_COUNT}" \
  --worker-machine-count "${WORKER_MACHINE_COUNT}" \
  --from "${TEMPLATE_PATH}" \
  | kubectl apply -f -
```

### ACK Managed Cluster

```bash
export CLUSTER_NAME="my-ack-cluster"
export ALICLOUD_REGION="cn-hangzhou"
export KUBERNETES_VERSION="1.34.3-aliyun.1"
export ALICLOUD_ACK_NODE_INSTANCE_TYPE="ecs.c6t.xlarge"
export ALICLOUD_VSWITCH_IDS="vsw-xxxxx"
export WORKER_MACHINE_COUNT=2

# For AssumeRole identity (optional):
export CAPALI_ASSUME_ROLE_ARN="acs:ram::<AccountId>:role/<RoleName>"

# Choose the template matching your identity mode:
#   Controller identity:  templates/cluster-template-ack.yaml
#   AssumeRole identity:  templates/cluster-template-ack-roleidentity.yaml
TEMPLATE_PATH="templates/cluster-template-ack.yaml"

clusterctl generate cluster "${CLUSTER_NAME}" \
  --kubernetes-version "${KUBERNETES_VERSION}" \
  --worker-machine-count "${WORKER_MACHINE_COUNT}" \
  --from "${TEMPLATE_PATH}" \
  | kubectl apply -f -
```

### Monitor Cluster Progress

```bash
# Watch cluster status
kubectl get cluster "${CLUSTER_NAME}" -o wide --watch

# Check machine status
kubectl get machines -l "cluster.x-k8s.io/cluster-name=${CLUSTER_NAME}"

# Retrieve workload cluster kubeconfig
clusterctl get kubeconfig "${CLUSTER_NAME}" > /tmp/${CLUSTER_NAME}.kubeconfig
kubectl --kubeconfig=/tmp/${CLUSTER_NAME}.kubeconfig get nodes
```

## Uninstall

```bash
# Delete workload clusters first
kubectl delete cluster "${CLUSTER_NAME}"

# Uninstall the Helm release
helm uninstall capali -n capali-system
```

> **Note:** CRDs are not removed by `helm uninstall` (Helm design). To remove them
> manually: `kubectl delete crds -l cluster.x-k8s.io/provider=infrastructure-alicloud`

## Configuration Reference

| Parameter | Description | Default |
|-----------|-------------|---------|
| `image.repository` | Controller image repository | `docker.io/webbertao/cluster-api-alicloud-controller` |
| `image.tag` | Controller image tag | `latest` |
| `image.pullPolicy` | Image pull policy | `IfNotPresent` |
| `replicaCount` | Controller replicas | `1` |
| `featureGates` | Feature gates string | `ACK=true,MachinePool=true,AutoControllerIdentityCreator=true` |
| `logLevel` | Log verbosity (0-5) | `0` |
| `credentials.create` | Create credentials Secret via Helm | `false` |
| `credentials.secretName` | Credentials Secret name | `capali-manager-credentials` |
| `credentials.accessKeyID` | Alibaba Cloud AccessKey ID | `""` |
| `credentials.accessKeySecret` | Alibaba Cloud AccessKey Secret | `""` |
| `webhook.enabled` | Enable admission webhooks | `true` |
| `certManager.enabled` | Enable cert-manager Issuer/Certificate | `true` |
| `capi-operator.enabled` | Deploy cluster-api-operator subchart | `true` |
| `resources` | Controller resource requests/limits | `{}` |
| `nodeSelector` | Node selector for controller pods | `{}` |
| `tolerations` | Tolerations for controller pods | control-plane tolerations |
| `affinity` | Affinity rules for controller pods | prefer control-plane nodes |
