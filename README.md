# Cluster API Provider AliCloud (CAPALI)

Kubernetes [Cluster API](https://cluster-api.sigs.k8s.io/) infrastructure provider for [Alibaba Cloud](https://www.alibabacloud.com/).

## Overview

CAPALI enables declarative, Kubernetes-style management of AliCloud infrastructure for Kubernetes clusters. It implements the Cluster API contracts to provision and manage:

- **VPCs** with VSwitches across availability zones
- **ECS instances** for control plane and worker nodes
- **SLB (Server Load Balancer)** for the control plane API endpoint
- **Security Groups** for network isolation
- **NAT Gateways** for outbound internet access
- **ACK (Alibaba Container Service for Kubernetes)** managed clusters with node pools (see [ACK Mode](#ack-mode-managed-kubernetes))

### Architecture

```
┌──────────────────────────────────────────────────┐
│              Management Cluster                  │
│  ┌────────────────────────────────────────────┐  │
│  │         CAPALI Controller Manager          │  │
│  │  ┌──────────────┐  ┌────────────────────┐  │  │
│  │  │   Cluster    │  │     Machine        │  │  │
│  │  │  Controller  │  │    Controller      │  │  │
│  │  └──────┬───────┘  └────────┬───────────┘  │  │
│  │         │                   │              │  │
│  │         ▼                   ▼              │  │
│  │  ┌────────────────────────────────────────┐│  │
│  │  │          AliCloud API Services         ││  │
│  │  │ VPC │ ECS │ SLB │ NAT │ Security │ ACK ││  │
│  │  └────────────────────────────────────────┘│  │
│  └────────────────────────────────────────────┘  │
│                                                  │
│  Cluster API Core  │  Bootstrap (kubeadm)        │
│  Control Plane     │  Infrastructure (CAPALI)    │
└──────────────────────────────────────────────────┘
```

## Prerequisites

| Tool | Version | Purpose |
|------|---------|---------|
| [Go](https://go.dev/) | 1.24.0+ | Build the controller |
| [Kind](https://kind.sigs.k8s.io/) | v0.20+ | Local management cluster |
| [kubectl](https://kubernetes.io/docs/tasks/tools/) | v1.28+ | Cluster interaction |
| [clusterctl](https://cluster-api.sigs.k8s.io/user/quick-start#install-clusterctl) | v1.9+ | Cluster API lifecycle management |
| [Docker](https://www.docker.com/) | 20.10+ | Container image builds |
| [kustomize](https://kustomize.io/) | v5.0+ | Manifest generation |

## Getting Started

### Quick Start with Kind

The drill scripts provide the fastest path to a working local setup — they build the controller
image, load it into Kind, install Cluster API components, and handle corporate CA trust automatically.

```bash
# 1. Clone the repo
git clone <repo-url> cluster-api-provider-ali
cd cluster-api-provider-ali

# 2. Set required env vars (see steps below for details)
export ALIBABA_CLOUD_ACCESS_KEY_ID=<your-access-key-id>
export ALIBABA_CLOUD_ACCESS_KEY_SECRET=<your-access-key-secret>
export CLUSTER_NAME=my-alicloud-cluster
export ALICLOUD_REGION=us-east-1
export ALICLOUD_SSH_KEY_NAME=my-ssh-key

# 3. Create a Kind management cluster with CAPALI installed
./hack/drill/create-kind-cluster.sh

# 4. Verify the controller is running
./hack/drill/verify-cluster.sh

# 5. Bootstrap RAM roles and deploy a workload cluster
CLUSTER_NAME=my-alicloud-cluster ./hack/drill/create-ram-role.sh
./hack/drill/deploy-workload-cluster.sh --watch

# 6. Clean up when done
./hack/drill/cleanup.sh
```


### Helm Installation

CAPALI also supports installation via Helm, using the [Cluster API Operator](https://kubernetes-sigs.github.io/cluster-api-operator) as a dependency. This approach provisions Cluster API core providers and the CAPALI controller in a single `helm install` command.

For detailed instructions, see the [Helm Chart Installation Guide](hack/charts/capali/INSTALL.md).

### 1. Set Up AliCloud Credentials

Create a secret in the management cluster with your AliCloud credentials:


```bash
export ALIBABA_CLOUD_ACCESS_KEY_ID=<your-access-key-id>
export ALIBABA_CLOUD_ACCESS_KEY_SECRET=<your-access-key-secret>

kubectl create secret generic capali-manager-credentials \
  -n capali-system \
  --from-literal=accessKeyID="${ALIBABA_CLOUD_ACCESS_KEY_ID}" \
  --from-literal=accessKeySecret="${ALIBABA_CLOUD_ACCESS_KEY_SECRET}"
```

> **Note:** `create-kind-cluster.sh` creates this secret automatically from environment variables if
> `ALIBABA_CLOUD_ACCESS_KEY_ID` and `ALIBABA_CLOUD_ACCESS_KEY_SECRET` are set before running the script.

### 2. Bootstrap ECS RAM Roles

Using ECS RAM roles is the recommended credential approach for workload clusters.
Rather than embedding static AK/SK in a ConfigMap inside the cluster, each ECS
instance is assigned a RAM role at launch.  The Cloud Controller Manager (CCM)
and other in-cluster components then retrieve short-lived STS credentials from
the [ECS instance metadata service](https://www.alibabacloud.com/help/en/ecs/user-guide/overview-of-instance-metadata)
(`http://100.100.100.200/latest/meta-data/ram/security-credentials/<role-name>`)
automatically.

This mirrors what `clusterawsadm bootstrap iam` does for CAPA on AWS.

#### Why RAM roles

| | RAM roles (default) | Static AK/SK |
|---|---|---|
| Credentials stored in cluster | No | Yes (ConfigMap in `kube-system`) |
| Automatic rotation | Yes (STS, 6-hour TTL) | No |
| Least-privilege per role | Enforced by role policy | Manual |
| Revocation without redeploying | Yes (detach policy) | No |

#### Create the RAM roles

Use the `clusteralicloudadm` management utility (analogous to `clusterawsadm`
in CAPA). It calls the AliCloud RAM API directly using the same
`alibabacloud-go` SDK already used by the CAPALI controller — **no `aliyun`
CLI or third-party tools required**.

Build it once:

```bash
make build-clusteralicloudadm   # output: bin/clusteralicloudadm
```

Then create the roles (requires RAM write permissions: `ram:CreateRole`,
`ram:CreatePolicy`, `ram:AttachPolicyToRole`):

```bash
export ALIBABA_CLOUD_ACCESS_KEY_ID=<your-access-key-id>
export ALIBABA_CLOUD_ACCESS_KEY_SECRET=<your-access-key-secret>

bin/clusteralicloudadm bootstrap ram create-roles \
  --cluster-name my-alicloud-cluster
```

This creates two RAM roles (trust **ECS** only — credentials for processes on the VM via the metadata service):

| Role | Default name | Used by |
|------|-------------|---------|
| Control plane | `<cluster-name>-control-plane` | CCM on control-plane ECS instances |
| Worker nodes | `<cluster-name>-nodes` | CCM on worker ECS instances |

CAPALI itself reconciles infrastructure using **management-cluster** credentials (`AliCloudClusterControllerIdentity`, static keys, or STS **AssumeRole**). That principal needs a **broader** policy than the instance roles above; export it with `bin/clusteralicloudadm bootstrap ram print-policy --type reconcile` and attach it to the **AssumeRole target** (or to the RAM user / role behind static keys), not to `*-control-plane` / `*-nodes`.

The command is **idempotent** — safe to re-run; existing roles and policy
versions are updated rather than duplicated.

Audit the exact permissions before applying:

```bash
bin/clusteralicloudadm bootstrap ram print-policy --type control-plane   # ECS instance role (CCM)
bin/clusteralicloudadm bootstrap ram print-policy --type nodes           # ECS instance role (CCM)
bin/clusteralicloudadm bootstrap ram print-policy --type reconcile      # CAPALI / AssumeRole target
```

To delete the roles when the cluster is gone:

```bash
bin/clusteralicloudadm bootstrap ram delete-roles \
  --cluster-name my-alicloud-cluster --yes
```

The drill wrapper `hack/drill/create-ram-role.sh` also works and will
auto-build the binary if `bin/clusteralicloudadm` is not present:

```bash
CLUSTER_NAME=my-alicloud-cluster ./hack/drill/create-ram-role.sh         # create
CLUSTER_NAME=my-alicloud-cluster ./hack/drill/create-ram-role.sh delete  # delete
```

### 3. Create a Workload Cluster

The default `cluster-template.yaml` assigns ECS RAM roles to both control-plane
and worker nodes — no static AK/SK is embedded in the cluster.

```bash
export CLUSTER_NAME=my-alicloud-cluster
export ALICLOUD_REGION=cn-hangzhou
export ALICLOUD_SSH_KEY_NAME=my-ssh-key
export ALICLOUD_CONTROL_PLANE_MACHINE_TYPE=ecs.g7.xlarge
export ALICLOUD_NODE_MACHINE_TYPE=ecs.g7.xlarge
export KUBERNETES_VERSION=v1.34.3
export CONTROL_PLANE_MACHINE_COUNT=3
export WORKER_MACHINE_COUNT=3

# Role names default to ${CLUSTER_NAME}-control-plane / ${CLUSTER_NAME}-nodes
# (matching create-ram-role.sh defaults).  Override if you used custom names:
# export ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME=my-cp-role
# export ALICLOUD_NODE_RAM_ROLE_NAME=my-node-role

clusterctl generate cluster ${CLUSTER_NAME} \
  --from templates/cluster-template.yaml | kubectl apply -f -
```

Or via the drill script:

```bash
export CLUSTER_NAME=my-alicloud-cluster
export ALICLOUD_REGION=cn-hangzhou
./hack/drill/deploy-workload-cluster.sh --watch
```

## ACK Mode (Managed Kubernetes)

CAPALI supports [Alibaba Container Service for Kubernetes (ACK)](https://www.alibabacloud.com/product/kubernetes),
which provides fully managed Kubernetes control planes on Alibaba Cloud — analogous to EKS on AWS.

In ACK mode, the control plane VMs are managed by Alibaba Cloud; you provision only node pools (worker
nodes). This is implemented via three new CRDs:

| CRD | Role |
|-----|------|
| `AliCloudManagedCluster` | Thin infrastructure cluster (mirrors endpoint/status from `AliCloudManagedControlPlane`) |
| `AliCloudManagedControlPlane` | ACK control plane — creates/manages the ACK cluster and kubeconfig |
| `AliCloudManagedMachinePool` | ACK node pool (maps to CAPI `MachinePool`) |

### Feature Gates

ACK support is controlled by two feature gates, both enabled by default:

| Gate | Default | Description |
|------|---------|-------------|
| `ACK` | `true` | Enables ACK controllers and webhooks |
| `MachinePool` | `true` | Enables the `AliCloudManagedMachinePool` controller |

### Required IAM Permissions

The `capali-manager-credentials` secret must have CS (Container Service) permissions:

```
cs:CreateCluster
cs:DescribeCluster
cs:DeleteCluster
cs:CreateClusterNodePool
cs:DescribeClusterNodePools
cs:DeleteClusterNodepool
cs:DescribeClusterUserKubeconfig
```

### Quick Start: Deploy an ACK Cluster

```bash
export CLUSTER_NAME=my-ack-cluster
export ALICLOUD_REGION=cn-hangzhou
export KUBERNETES_VERSION=1.34.3-aliyun.1
export ACK_NODE_INSTANCE_TYPE=ecs.e-c1m2.xlarge

./hack/drill/deploy-workload-cluster-ack.sh --watch
```

Or with `clusterctl` directly:

```bash
clusterctl generate cluster ${CLUSTER_NAME} \
  --from templates/cluster-template-ack.yaml | kubectl apply -f -
```

### ACK Template Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `CLUSTER_NAME` | ACK cluster name | (required) |
| `ALICLOUD_REGION` | Alibaba Cloud region | (required) |
| `KUBERNETES_VERSION` | ACK Kubernetes version (e.g. `1.34.3-aliyun.1`) | (required) |
| `ACK_CLUSTER_TYPE` | Cluster type: `ManagedKubernetes` or `ServerlessKubernetes` | `ManagedKubernetes` |
| `ACK_WORKER_MACHINE_COUNT` | Number of worker nodes in the node pool | `2` |
| `ACK_NODE_INSTANCE_TYPE` | ECS instance type for node pool workers | `ecs.e-c1m2.xlarge` |
| `ACK_NODE_IMAGE_TYPE` | OS image type: `AliyunLinux3`, `ContainerOS`, etc. | `AliyunLinux3` |
| `ACK_VSWITCH_IDS` | Comma-separated VSwitch IDs for node pool (optional) | (CAPALI provisions VSwitches) |
| `ACK_CLUSTER_ID` | Adopt a pre-existing ACK cluster (BYO ACK) | (new cluster) |

### Architecture Difference: ACK vs Self-Managed

| Aspect | Self-Managed (`cluster-template.yaml`) | ACK (`cluster-template-ack.yaml`) |
|--------|---------------------------------------|------------------------------------|
| Control plane VMs | Provisioned by CAPALI via ECS | Managed by Alibaba Cloud (ACK) |
| Worker nodes | `AliCloudMachine` (individual ECS) | `AliCloudManagedMachinePool` (ACK node pool) |
| Bootstrap | `KubeadmControlPlane` + kubeadm | Handled by ACK |
| Control plane CRD | `AliCloudCluster` | `AliCloudManagedCluster` + `AliCloudManagedControlPlane` |
| Kubeconfig | Generated by kubeadm | Retrieved from ACK API |

## Bring Your Own Infrastructure (BYO)

CAPALI supports re-using pre-existing AliCloud network resources instead of creating new ones.
This is useful when:

- Your organisation enforces a shared, centrally managed VPC topology.
- Network resources are provisioned by a separate team or IaC pipeline (Terraform, Pulumi, etc.).
- You want to keep networking resources alive across cluster lifecycle events.

### How it works

| YAML field | Behaviour |
|-----------|-----------|
| `spec.network.vpc.id` set, no `kubernetes.io/cluster/<name>=owned` tag | VPC is **unmanaged**: CAPALI adopts it (applies `shared` tag) but **never deletes it** |
| `spec.network.vswitches[*].resourceID` set to a real `vsw-...` ID | CAPALI describes the VSwitch and adopts it; does **not** create a new one |
| `spec.network.vswitches` empty with `vpc.id` set | CAPALI **auto-plans** new VSwitches inside the BYO VPC — only use this if you want mixed BYO VPC + managed subnets |

Security groups, the API-server SLB, and ECS instances are always created by CAPALI even in BYO mode.

### Step 1 — provision cloud resources

`hack/drill/provision-byo-infra.sh` creates a VPC, public + private VSwitches, a NAT Gateway, and an EIP, then writes all resource IDs to `hack/drill/byo-infra.env`. It also pre-tags every resource with the Kubernetes cloud-provider tags required by the CCM (see [BYO resource tagging](#byo-resource-tagging) below).

```bash
export CLUSTER_NAME=drill-byo
export ALICLOUD_REGION=cn-hangzhou
export ALICLOUD_ZONE_A=cn-hangzhou-a

# Optional: override CIDRs (defaults shown)
# export BYO_VPC_CIDR=10.0.0.0/8
# export BYO_PRIVATE_CIDR=10.0.0.0/24
# export BYO_PUBLIC_CIDR=10.0.1.0/24

./hack/drill/provision-byo-infra.sh
```

The script prints all created IDs and writes `hack/drill/byo-infra.env` (gitignored).

### Step 2 — deploy the workload cluster

`hack/drill/deploy-workload-cluster-byo.sh` sources `byo-infra.env` automatically, sets `TEMPLATE_PATH` to `templates/cluster-template-byo.yaml`, and delegates to the standard `deploy-workload-cluster.sh`.

```bash
export CLUSTER_NAME=drill-byo
export ALICLOUD_REGION=cn-hangzhou
export ALICLOUD_SSH_KEY_NAME=capali-ssh
export KUBERNETES_VERSION=v1.30.0

./hack/drill/deploy-workload-cluster-byo.sh --watch
```

All `--watch`, `--dry-run`, and `--watch-only` flags from `deploy-workload-cluster.sh` are supported.

### Step 3 — teardown

Delete the Cluster API resources first (CAPALI skips deleting unmanaged VPC/VSwitches automatically), then remove the BYO infrastructure:

```bash
# Delete workload cluster (CAPALI will not delete the BYO VPC or VSwitches)
CLUSTER_NAME=drill-byo ./hack/drill/delete-workload-cluster.sh

# Delete the pre-provisioned cloud resources
CLUSTER_NAME=drill-byo ALICLOUD_REGION=cn-hangzhou \
  ./hack/drill/provision-byo-infra.sh delete
```

### Using an existing VPC manually (without the provision script)

If you already have a VPC and VSwitches, export the IDs directly and use `TEMPLATE_PATH`:

```bash
export CLUSTER_NAME=my-cluster
export ALICLOUD_REGION=cn-hangzhou
export ALICLOUD_VPC_ID=vpc-bp1xxxxxxxxxxxxxxxx
export ALICLOUD_VPC_CIDR=10.0.0.0/8
export ALICLOUD_ZONE_A=cn-hangzhou-a
export ALICLOUD_VSWITCH_PRIVATE_A_ID=vsw-bp1xxxxxxxxxxxxxxxx
export ALICLOUD_VSWITCH_PRIVATE_A_CIDR=10.0.0.0/24
export ALICLOUD_VSWITCH_PUBLIC_A_ID=vsw-bp1yyyyyyyyyyyyyyyy
export ALICLOUD_VSWITCH_PUBLIC_A_CIDR=10.0.1.0/24

TEMPLATE_PATH=templates/cluster-template-byo.yaml \
  ./hack/drill/deploy-workload-cluster.sh --watch
```

### BYO template variable reference

The following variables are required in addition to the standard cluster template variables when using `cluster-template-byo.yaml`:

| Variable | Description | Example |
|----------|-------------|---------|
| `ALICLOUD_VPC_ID` | Existing VPC ID | `vpc-bp1...` |
| `ALICLOUD_VPC_CIDR` | CIDR of the existing VPC | `10.0.0.0/8` |
| `ALICLOUD_ZONE_A` | Availability zone for the VSwitches | `cn-hangzhou-a` |
| `ALICLOUD_VSWITCH_PRIVATE_A_ID` | Existing private VSwitch ID | `vsw-bp1...` |
| `ALICLOUD_VSWITCH_PRIVATE_A_CIDR` | CIDR of the private VSwitch | `10.0.0.0/24` |
| `ALICLOUD_VSWITCH_PUBLIC_A_ID` | Existing public VSwitch ID | `vsw-bp1...` |
| `ALICLOUD_VSWITCH_PUBLIC_A_CIDR` | CIDR of the public VSwitch | `10.0.1.0/24` |

## Development

### Build

```bash
# Generate deepcopy and default functions
make generate

# Generate CRD, RBAC, and webhook manifests
make manifests

# Build the controller binary
make build

# Build the clusteralicloudadm management utility (RAM role bootstrap, etc.)
make build-clusteralicloudadm   # output: bin/clusteralicloudadm

# Run tests
make test

# Build the Docker image
make docker-build

# Push the Docker image
make docker-push
```

### Run Locally

```bash
# Install CRDs into a cluster (uses kustomize so CAPI contract labels are present;
# do not kubectl apply raw files under config/crd/bases alone with cluster-api core)
make install

# Run the controller locally (outside the cluster)
make run

# Uninstall CRDs
make uninstall
```

### Deploy to a Cluster

```bash
# Deploy the controller to the cluster
make deploy

# Undeploy the controller
make undeploy
```

### Generate Release Manifests

```bash
make release-manifests TAG=v0.1.0
# Output: out/infrastructure-components.yaml
```

## Project Structure

```
.
├── api/v1beta2/           # Infrastructure API type definitions (CRDs)
│   ├── alicloudcluster_types.go          # Self-managed cluster
│   ├── alicloudmanagedcluster_types.go   # ACK managed cluster infrastructure
│   └── ...
├── controlplane/
│   └── ack/
│       ├── api/v1beta2/   # ACK control plane API types (AliCloudManagedControlPlane)
│       ├── controllers/   # ACK control plane reconciler
│       └── webhooks/      # ACK control plane webhooks
├── exp/
│   ├── api/v1beta2/       # Experimental API types (AliCloudManagedMachinePool)
│   ├── controllers/       # MachinePool reconciler
│   └── webhooks/          # MachinePool webhooks
├── feature/               # Feature gates (ACK, MachinePool)
├── config/
│   ├── crd/               # CRD manifests (auto-generated)
│   ├── default/           # Default kustomize overlay
│   ├── manager/           # Controller manager deployment
│   ├── rbac/              # RBAC roles and bindings
│   ├── webhook/           # Webhook configuration
│   └── certmanager/       # TLS certificate for webhooks
├── controllers/           # Reconciliation controllers
├── pkg/
│   ├── cloud/
│   │   ├── services/
│   │   │   ├── ack/       # ACK CS SDK service layer (cluster, nodepool, config, errors)
│   │   │   ├── ecs/       # ECS service
│   │   │   ├── vpc/       # VPC service
│   │   │   ├── slb/       # SLB service
│   │   │   └── securitygroup/ # Security Group service
│   │   └── scope/         # Controller scopes (ClusterScope, ManagedControlPlaneScope)
├── cmd/
│   └── clusteralicloudadm/    # Management utility (analogous to clusterawsadm in CAPA)
│       ├── main.go                # Entrypoint
│       ├── cmd/                   # Cobra command tree (bootstrap → ram → create-roles/delete-roles)
│       └── ram/                   # RAM SDK service layer and policy documents
├── hack/
│   └── drill/             # Development & testing scripts
│       ├── corp-ca.sh         # Corporate CA helper library (sourced by other scripts)
│       ├── corp-ca.env.example  # Template for local CA configuration (copy → corp-ca.env)
│       ├── create-ram-role.sh   # Thin wrapper around clusteralicloudadm (auto-builds if needed)
│       ├── provision-byo-infra.sh              # Create/delete BYO VPC, VSwitches, NAT Gateway
│       ├── deploy-workload-cluster-byo.sh      # Deploy cluster using BYO template
│       └── deploy-workload-cluster-ack.sh      # Deploy ACK managed cluster
├── templates/             # Cluster templates for clusterctl
│   ├── cluster-template.yaml              # Default template (ECS instance RAM roles for nodes)
│   ├── cluster-template-roleidentity.yaml # AliCloudClusterRoleIdentity + identityRef (STS AssumeRole)
│   ├── cluster-template-byo.yaml          # Bring Your Own VPC/VSwitch infrastructure
│   └── cluster-template-ack.yaml          # ACK managed Kubernetes cluster
├── Dockerfile
├── Makefile
└── main.go
```

## Custom Resource Types

### Self-Managed Cluster (ECS-based)

| Kind | Description |
|------|-------------|
| `AliCloudCluster` | AliCloud VPC-based cluster infrastructure (VPC, SLB, security groups) |
| `AliCloudMachine` | ECS instance for a Kubernetes node |
| `AliCloudMachineTemplate` | Template for creating `AliCloudMachine` instances |
| `AliCloudClusterTemplate` | Template for creating `AliCloudCluster` instances |

### ACK Managed Cluster

| Kind | Description |
|------|-------------|
| `AliCloudManagedCluster` | Thin infrastructure cluster for ACK (mirrors endpoint from control plane) |
| `AliCloudManagedClusterTemplate` | Template for `AliCloudManagedCluster` (ClusterClass) |
| `AliCloudManagedControlPlane` | ACK control plane — provisions and manages the ACK cluster |
| `AliCloudManagedControlPlaneTemplate` | Template for `AliCloudManagedControlPlane` (ClusterClass) |
| `AliCloudManagedMachinePool` | ACK node pool (maps to CAPI `MachinePool`) |

### Identity

| Kind | Description |
|------|-------------|
| `AliCloudClusterControllerIdentity` | Singleton identity used by the controller (all clusters) |
| `AliCloudClusterStaticIdentity` | Static AK/SK credentials for a specific cluster |
| `AliCloudClusterRoleIdentity` | STS **AssumeRole** into a RAM role for reconciling a specific cluster (CAPA [`AWSClusterRoleIdentity`](https://cluster-api-aws.sigs.k8s.io/topics/multitenancy#awsclusterroleidentity) equivalent) |

#### AssumeRole identity (`AliCloudClusterRoleIdentity`)

For multi-tenant or least-privilege setups, you can point `AliCloudCluster.spec.identityRef` at an **`AliCloudClusterRoleIdentity`**. The controller resolves `spec.sourceIdentityRef` (usually the singleton `AliCloudClusterControllerIdentity` / `default`, backed by `capali-manager-credentials`), calls Alibaba **STS `AssumeRole`**, and reconciles the cluster with **temporary credentials** for `spec.roleARN`.

This is **not** the same as **ECS instance RAM roles** (`AliCloudMachine` / template `ramRoleName`), which supply credentials to CCM on the node via the instance metadata service.

**RAM role ARN format** (passed as `roleARN` and as `CAPALI_ASSUME_ROLE_ARN` for the drill template):

`acs:ram::<AccountId>:role/<RoleName>`

**Setup order**

1. **Target RAM role** (the role CAPALI will assume): create a custom policy whose actions cover self-managed cluster reconciliation (ECS, VPC, SLB, NAT, tags, `ram:PassRole`, etc.). The JSON shipped with this repo is the source of truth: `clusteralicloudadm bootstrap ram print-policy --type reconcile` (implemented in [`cmd/clusteralicloudadm/ram/policies.go`](cmd/clusteralicloudadm/ram/policies.go) as `WorkloadReconcilePolicy()`). Attach that policy to the target role. Do **not** use `print-policy --type control-plane` for this — that JSON is only for the ECS instance RAM role that runs CCM on nodes.
2. **Trust policy** on the **target** role: allow the **source principal** to assume the role. For a lab in one account you may trust `acs:ram::<AccountId>:root`. For least privilege, trust only the RAM user used by the controller, e.g. `acs:ram::<AccountId>:user/<LoginName>` (the principal behind `capali-manager-credentials`).
3. **Source principal** (RAM user or role whose AK/SK the controller uses): grant **`sts:AssumeRole`** on resource **`acs:ram::<AccountId>:role/<RoleName>`** (the target role ARN).
4. Ensure **`AliCloudClusterControllerIdentity`** `default` exists ([`config/samples/infrastructure_v1beta2_alicloudclustercontrolleridentity.yaml`](config/samples/infrastructure_v1beta2_alicloudclustercontrolleridentity.yaml)) and the management cluster secret uses that principal’s keys.

**Drill / `clusterctl` template**

Use [`templates/cluster-template-roleidentity.yaml`](templates/cluster-template-roleidentity.yaml) and set the ARN before deploying:

```bash
export CAPALI_ASSUME_ROLE_ARN="acs:ram::1234567890123456:role/capali-drill-reconcile"
export TEMPLATE_PATH="${PWD}/templates/cluster-template-roleidentity.yaml"
./hack/drill/deploy-workload-cluster.sh --dry-run   # or --watch
```

`deploy-workload-cluster.sh` requires `CAPALI_ASSUME_ROLE_ARN` when `TEMPLATE_PATH` ends with `cluster-template-roleidentity.yaml`.

You can create and attach policies via the RAM console or the `aliyun ram` CLI; keep trust and `sts:AssumeRole` resource ARNs aligned with the principals you use in production.

## Template Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `CLUSTER_NAME` | Name of the workload cluster | (required) |
| `ALICLOUD_REGION` | AliCloud region | (required) |
| `ALICLOUD_SSH_KEY_NAME` | Name of the SSH key pair | (required) |
| `KUBERNETES_VERSION` | Kubernetes version to deploy | (required) |
| `CONTROL_PLANE_MACHINE_COUNT` | Number of control plane nodes | (required) |
| `WORKER_MACHINE_COUNT` | Number of worker nodes | (required) |
| `ALICLOUD_CONTROL_PLANE_MACHINE_TYPE` | ECS instance type for control plane | `ecs.g7.xlarge` |
| `ALICLOUD_NODE_MACHINE_TYPE` | ECS instance type for workers | `ecs.g7.xlarge` |
| `ALICLOUD_CONTROL_PLANE_RAM_ROLE_NAME` | RAM role name for control-plane ECS instances | `${CLUSTER_NAME}-control-plane` |
| `ALICLOUD_NODE_RAM_ROLE_NAME` | RAM role name for worker ECS instances | `${CLUSTER_NAME}-nodes` |
| `CAPALI_ASSUME_ROLE_ARN` | Target RAM role ARN for `cluster-template-roleidentity.yaml` (`acs:ram::...:role/...`) | (required for that template) |

## AliCloud Resource Tags

CAPALI automatically applies a consistent set of tags to every AliCloud resource it creates.
These tags serve four purposes: **ownership tracking**, **garbage collection**, **role identification**,
and **filtering** during reconciliation.  All tag logic lives in
`api/v1beta2/tags.go` and `pkg/cloud/tags/tags.go`.

### Ownership tags (applied to every CAPALI-managed resource)

| Tag key | Example value | Meaning |
|---------|--------------|---------|
| `kubernetes.io/cluster/<CLUSTER_NAME>` | `owned` | Marks a resource as belonging to the named cluster. The value `owned` means CAPALI created and fully controls the resource; it will be deleted on cluster teardown. The value `shared` means the resource was pre-provisioned externally (BYO VPC/VSwitch) — CAPALI will **not** delete it. |
| `sigs.k8s.io/cluster-api-provider-alicloud/role` | `owned` | Secondary ownership tag set to the same lifecycle value (`owned` or `shared`). Used by the controller to confirm a resource is managed by this provider instance without relying solely on the `kubernetes.io/cluster/` key. |

These two tags are set together by every call to `tags.Build()`.

### Role tag (resource-type identification)

| Tag key | Possible values | Meaning |
|---------|----------------|---------|
| `sigs.k8s.io/cluster-api-provider-alicloud/cluster-api-role` | `apiserver` | Resource is related to the Kubernetes control-plane API server — set on control-plane ECS instances and on the SLB that fronts the API server. |
| | `common` | Resource is a general worker-node ECS instance. |
| | `bastion` | Resource is the optional bastion ECS instance used for SSH access. |
| | `public` | VSwitch is a public-facing subnet (has a route to an Internet Gateway / NAT EIP). |
| | `private` | VSwitch is a private/internal subnet with no direct internet route. |

The role tag is the primary filter used by the controller during reconciliation and cleanup. For example:
- When looking for the cluster's SLB, the service queries for SLBs tagged `cluster-api-role=apiserver` + `kubernetes.io/cluster/<CLUSTER_NAME>=owned`.
- When sweeping orphaned ECS instances, the code filters by the cluster ownership tag.
- When listing bastion instances, it filters by `cluster-api-role=bastion`.

### CCM SLB selection tags (VSwitches)

The AliCloud Cloud Controller Manager (CCM) uses these VSwitch-level tags to select which subnet
to use when creating SLB instances for `Service` objects of type `LoadBalancer`:

| Tag key | Value | Applied to | Meaning |
|---------|-------|-----------|---------|
| `kubernetes.io/role/internal-slb` | `1` | Private VSwitches | CCM creates **internal** SLBs in this VSwitch |
| `kubernetes.io/role/slb` | `1` | Public VSwitches | CCM creates **internet-facing** SLBs in this VSwitch |

CAPALI applies these tags automatically:
- **Managed VSwitches** (created by CAPALI): tagged at creation time.
- **BYO VSwitches** (pre-existing): tagged during reconciliation with `shared` lifecycle + appropriate SLB role tag. The `provision-byo-infra.sh` script also pre-applies these tags so they are present before the first reconcile.

> **Note:** These tags mirror the CAPA equivalent (`kubernetes.io/role/internal-elb` / `kubernetes.io/role/elb` for AWS ELB). AliCloud uses **SLB** (Server Load Balancer) instead of ELB.

### VSwitch association tag (CNI / secondary VSwitch)

| Tag key | Possible values | Meaning |
|---------|----------------|---------|
| `sigs.k8s.io/cluster-api-provider-alicloud/association` | `primary` | VSwitch is the main subnet for node primary ENIs. |
| | `secondary` | VSwitch is reserved for secondary ENIs used by CNI plugins such as **Terway** in ENI mode. Secondary VSwitches are excluded from the primary VSwitch pool during machine scheduling. |

### Resource name tag

| Tag key | Example value | Meaning |
|---------|--------------|---------|
| `Name` | `my-cluster-bastion` | Human-readable name for the resource in the AliCloud console. Set automatically from the cluster name and role (e.g. `<cluster>-bastion`, `<cluster>-apiserver`). |

### Tag lifecycle and shared resources

| Lifecycle value | Who sets it | Controller behaviour |
|----------------|------------|---------------------|
| `owned` | CAPALI, on every resource it creates | Resource is deleted when the cluster is deleted |
| `shared` | Pre-set by the operator on externally managed resources (e.g. BYO VPC) | Controller reads and uses the resource but **never deletes** it |

### BYO resource tagging

When using BYO infrastructure, resources must carry the correct tags before deployment.
`provision-byo-infra.sh` applies them automatically; if provisioning manually, set:

| Resource | Required tags |
|----------|--------------|
| VPC | `kubernetes.io/cluster/<CLUSTER_NAME>=shared` |
| Private VSwitch | `kubernetes.io/cluster/<CLUSTER_NAME>=shared`, `kubernetes.io/role/internal-slb=1` |
| Public VSwitch | `kubernetes.io/cluster/<CLUSTER_NAME>=shared`, `kubernetes.io/role/slb=1` |

Without the `shared` lifecycle tag, CAPALI will attempt to delete the VPC on cluster teardown
and fail with a `DependencyViolation` error (the VSwitches still exist inside it).

### Filtering with the `aliyun` CLI

Because every CAPALI resource carries these tags, you can query all cluster resources directly:

```bash
CLUSTER_NAME="drill-cc-cluster"
REGION_ID="cn-hangzhou"

# All ECS instances owned by the cluster
aliyun ecs DescribeInstances \
  --RegionId "${REGION_ID}" \
  --Tag.1.Key "kubernetes.io/cluster/${CLUSTER_NAME}" \
  --Tag.1.Value owned

# Only worker nodes
aliyun ecs DescribeInstances \
  --RegionId "${REGION_ID}" \
  --Tag.1.Key "kubernetes.io/cluster/${CLUSTER_NAME}" \
  --Tag.1.Value owned \
  --Tag.2.Key "sigs.k8s.io/cluster-api-provider-alicloud/cluster-api-role" \
  --Tag.2.Value common

# Only control-plane nodes
aliyun ecs DescribeInstances \
  --RegionId "${REGION_ID}" \
  --Tag.1.Key "kubernetes.io/cluster/${CLUSTER_NAME}" \
  --Tag.1.Value owned \
  --Tag.2.Key "sigs.k8s.io/cluster-api-provider-alicloud/cluster-api-role" \
  --Tag.2.Value apiserver
```

### Tag reference summary

| Tag key | Applied to | Values | Purpose |
|---------|-----------|--------|---------|
| `kubernetes.io/cluster/<CLUSTER_NAME>` | VPC, VSwitch, NAT, SLB, ECS, Security Group | `owned` / `shared` | Cluster ownership; drives garbage collection |
| `sigs.k8s.io/cluster-api-provider-alicloud/role` | Same as above | `owned` / `shared` | Provider ownership confirmation |
| `sigs.k8s.io/cluster-api-provider-alicloud/cluster-api-role` | ECS, SLB, Security Group | `apiserver` / `common` / `bastion` / `public` / `private` | Resource role; used for reconciliation filtering |
| `kubernetes.io/role/internal-slb` | Private VSwitch | `1` | CCM selects this VSwitch for internal SLBs |
| `kubernetes.io/role/slb` | Public VSwitch | `1` | CCM selects this VSwitch for internet-facing SLBs |
| `sigs.k8s.io/cluster-api-provider-alicloud/association` | VSwitch | `primary` / `secondary` | CNI VSwitch classification (Terway ENI mode) |
| `Name` | ECS, SLB, NAT, Security Group, VSwitch | `<cluster>-<role>[-<zone>]` | Human-readable name in AliCloud console |

## License


Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE) for details.

## Contact

If you are interested in co-developing and improving this project, contact [webber.tao@gmail.com](mailto:webber.tao@gmail.com).
