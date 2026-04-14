#!/usr/bin/env bash
# use-ecs-ram-role.sh — use ECS instance RAM role for CAPALI on the management cluster
# (CAPA-style "IAM roles in management cluster":
# https://cluster-api-aws.sigs.k8s.io/topics/using-iam-roles-in-mgmt-cluster )
#
# Prerequisites:
#   1. Management cluster runs on Alibaba Cloud ECS (or hybrid) where control-plane
#      nodes can reach the ECS metadata endpoint (100.100.100.200).
#   2. A RAM role is attached to those ECS instances with permissions CAPALI needs
#      to reconcile workload clusters (ECS, VPC, SLB, NAT, ram:PassRole, etc.) —
#      same class as the AssumeRole target policy, NOT the CCM-only instance roles
#      from `bootstrap ram create-roles` (those are for workload node metadata).
#      Build the policy JSON with:
#        bin/clusteralicloudadm bootstrap ram print-policy --type reconcile
#      Create a RAM role trusted by ecs.aliyuncs.com, attach that policy, then
#      assign the role to the management-cluster ECS instances.
#   3. kubectl context targets the management cluster (kubeconfig set).
#   4. AliCloudClusterControllerIdentity named "default" exists (see
#      config/samples/infrastructure_v1beta2_alicloudclustercontrolleridentity.yaml).
#      Optional: set spec.ecsMetadataRoleName if you want to pin the role name
#      instead of auto-discovery from metadata.
#
# Usage:
#   ./hack/drill/use-ecs-ram-role.sh              # print steps only
#   ./hack/drill/use-ecs-ram-role.sh apply        # run zero-credentials + rollout-controller
#
# Flags for apply (passed after "apply"):
#   --kubeconfig PATH   --namespace NS  (forwarded to clusteralicloudadm)
#
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
BIN="${REPO_ROOT}/bin/clusteralicloudadm"

print_steps() {
  cat <<'EOF'
== ECS RAM role for CAPALI (management cluster)

1) Attach a RAM role whose policy matches CAPALI reconciliation (see
   `clusteralicloudadm bootstrap ram print-policy --type reconcile`) to the ECS
   instance(s) hosting the management cluster control-plane nodes.

2) (Optional) Patch AliCloudClusterControllerIdentity default:
     kubectl edit alicloudclustercontrolleridentity default
   Set spec.ecsMetadataRoleName if the role name should be explicit.

3) Clear static keys in the manager Secret and restart the controller:

     make build-clusteralicloudadm
     bin/clusteralicloudadm controller zero-credentials --namespace capali-system
     bin/clusteralicloudadm controller rollout-controller --namespace capali-system

   Or use this script:  ./hack/drill/use-ecs-ram-role.sh apply

4) Verify: controller pods become Ready; workload reconciliation succeeds without
   populated accessKeyID/accessKeySecret in the Secret (env vars empty → ECS metadata).

EOF
}

run_apply() {
  shift || true
  if [[ ! -x "${BIN}" ]]; then
    echo "==> Building ${BIN}..."
    (cd "${REPO_ROOT}" && make build-clusteralicloudadm)
  fi
  echo "==> Zeroing manager credentials secret..."
  "${BIN}" controller zero-credentials "$@"
  echo "==> Rolling controller..."
  "${BIN}" controller rollout-controller "$@"
  echo "==> Done. Watch: kubectl get pods -n capali-system -w"
}

case "${1:-}" in
  apply)
    run_apply "$@"
    ;;
  -h|--help|help)
    print_steps
    echo "Options:"
    echo "  apply   Build clusteralicloudadm if needed, then zero-credentials + rollout-controller"
    echo "          (extra args forwarded, e.g. --kubeconfig /path/to/kubeconfig)"
    ;;
  "")
    print_steps
    ;;
  *)
    echo "Unknown argument: $1" >&2
    echo "Use: $0 [apply|--help]" >&2
    exit 1
    ;;
esac
