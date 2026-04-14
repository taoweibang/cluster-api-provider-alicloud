/*
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package ram contains the `clusteralicloudadm bootstrap ram` subcommand.
package ram

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	rambootstrap "sigs.k8s.io/cluster-api-provider-alicloud/v2/cmd/clusteralicloudadm/ram"
)

// RootCmd returns the bootstrap ram subcommand.
func RootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ram [command]",
		Short: "Manage RAM roles for CAPALI workload clusters",
		Long: `Create or delete the RAM roles that ECS instances need to authenticate
to AliCloud APIs without static credentials.

Two roles are managed per cluster (both trust ecs.aliyuncs.com for the
instance metadata service — they are not used for STS AssumeRole from
the management cluster):
  <CLUSTER_NAME>-control-plane  CCM permissions on control-plane ECS instances.
  <CLUSTER_NAME>-nodes          CCM permissions on worker ECS instances.

CAPALI reconciliation (VPC, RunInstances, SLB for API server, etc.) uses
the controller identity (static AK/SK or AssumeRole). For the JSON to attach
to that target role, use: print-policy --type reconcile

For ACK managed clusters, use: print-policy --type ack-reconcile

Both roles trust ecs.aliyuncs.com as the assume-role principal, which is
required for ECS instance RAM role association.

Credentials are read from ALIBABA_CLOUD_ACCESS_KEY_ID / ALIBABA_CLOUD_ACCESS_KEY_SECRET
environment variables.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(createRolesCmd())
	cmd.AddCommand(deleteRolesCmd())
	cmd.AddCommand(printPolicyCmd())

	return cmd
}

// commonFlags holds flags shared across subcommands.
type commonFlags struct {
	clusterName          string
	controlPlaneRoleName string
	nodeRoleName         string
}

func addCommonFlags(cmd *cobra.Command, f *commonFlags) {
	cmd.Flags().StringVar(&f.clusterName, "cluster-name", "capali-cluster",
		"Name of the workload cluster (used to derive role names)")
	cmd.Flags().StringVar(&f.controlPlaneRoleName, "control-plane-role-name", "",
		"Override the control-plane RAM role name (default: <cluster-name>-control-plane)")
	cmd.Flags().StringVar(&f.nodeRoleName, "node-role-name", "",
		"Override the worker node RAM role name (default: <cluster-name>-nodes)")
}

func resolveRoleNames(f *commonFlags) (cpRole, nodeRole string) {
	cpRole = f.controlPlaneRoleName
	if cpRole == "" {
		cpRole = f.clusterName + "-control-plane"
	}
	nodeRole = f.nodeRoleName
	if nodeRole == "" {
		nodeRole = f.clusterName + "-nodes"
	}
	return
}

func createRolesCmd() *cobra.Command {
	var f commonFlags

	cmd := &cobra.Command{
		Use:   "create-roles",
		Short: "Create RAM roles for a CAPALI workload cluster",
		Long: `Create the two RAM roles required by CAPALI workload cluster ECS instances.

Reads credentials from ALIBABA_CLOUD_ACCESS_KEY_ID / ALIBABA_CLOUD_ACCESS_KEY_SECRET
(or the ALICLOUD_* aliases). The caller must have ram:CreateRole, ram:CreatePolicy,
and ram:AttachPolicyToRole permissions.

Idempotent: existing roles and policies are updated, not duplicated.

Example:
  clusteralicloudadm bootstrap ram create-roles \
    --cluster-name my-cluster`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cpRole, nodeRole := resolveRoleNames(&f)

			svc, err := rambootstrap.NewService()
			if err != nil {
				return err
			}

			fmt.Printf("==> Creating CAPALI RAM roles for cluster %q\n\n", f.clusterName)

			if err := svc.CreateOrUpdateRole(
				cpRole,
				fmt.Sprintf("CAPALI control-plane ECS instance role for cluster %s: CCM on control-plane nodes", f.clusterName),
				rambootstrap.ControlPlanePolicy(),
			); err != nil {
				return fmt.Errorf("control-plane role: %w", err)
			}

			fmt.Println()

			if err := svc.CreateOrUpdateRole(
				nodeRole,
				fmt.Sprintf("CAPALI worker node role for cluster %s: minimal CCM permissions", f.clusterName),
				rambootstrap.NodePolicy(),
			); err != nil {
				return fmt.Errorf("node role: %w", err)
			}

			fmt.Printf(`
==> RAM roles ready.

    Control-plane role : %s
    Worker node role   : %s

Next: deploy the workload cluster using the RAM role template:

  export CLUSTER_NAME=%s
  export TEMPLATE_PATH=templates/cluster-template-ramrole.yaml
  ./hack/drill/deploy-workload-cluster.sh

No ALIBABA_CLOUD_ACCESS_KEY_ID_B64 / ALIBABA_CLOUD_ACCESS_KEY_SECRET_B64 are needed
when using the RAM role template — the CCM reads credentials from the ECS
instance metadata service automatically.
`, cpRole, nodeRole, f.clusterName)

			return nil
		},
	}

	addCommonFlags(cmd, &f)
	return cmd
}

func deleteRolesCmd() *cobra.Command {
	var f commonFlags
	var force bool

	cmd := &cobra.Command{
		Use:   "delete-roles",
		Short: "Delete RAM roles created for a CAPALI workload cluster",
		Long: `Delete the RAM roles and their managed policies created by create-roles.

Example:
  clusteralicloudadm bootstrap ram delete-roles \
    --cluster-name my-cluster`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cpRole, nodeRole := resolveRoleNames(&f)

			if !force {
				fmt.Fprintf(os.Stderr,
					"WARNING: this will delete RAM roles %q and %q and their policies.\n"+
						"Run with --yes to confirm.\n", cpRole, nodeRole)
				return fmt.Errorf("aborted: use --yes to confirm deletion")
			}

			svc, err := rambootstrap.NewService()
			if err != nil {
				return err
			}

			fmt.Printf("==> Deleting CAPALI RAM roles for cluster %q\n\n", f.clusterName)

			for _, role := range []string{cpRole, nodeRole} {
				if err := svc.DeleteRole(role); err != nil {
					return fmt.Errorf("deleting role %q: %w", role, err)
				}
			}

			fmt.Println("\n==> Done.")
			return nil
		},
	}

	addCommonFlags(cmd, &f)
	cmd.Flags().BoolVar(&force, "yes", false, "Confirm deletion without interactive prompt")
	return cmd
}

func printPolicyCmd() *cobra.Command {
	var policyType string

	cmd := &cobra.Command{
		Use:   "print-policy",
		Short: "Print the RAM policy document for the given role type",
		Long: `Print the policy JSON for auditing or attaching in the RAM console.

  --type control-plane   ECS instance role for control-plane nodes (CCM only)
  --type nodes           ECS instance role for worker nodes (CCM only)
  --type reconcile       Self-managed cluster reconciliation (static identity or
                         AliCloudClusterRoleIdentity AssumeRole target): ECS/VPC/SLB/NAT, ram:PassRole
  --type ack-reconcile   ACK managed cluster reconciliation: CS cluster and node pool
                         lifecycle, VPC/security group reconciliation, ram:PassRole`,
		RunE: func(_ *cobra.Command, _ []string) error {
			switch policyType {
			case "control-plane", "cp":
				fmt.Println(rambootstrap.ControlPlanePolicy())
			case "nodes", "node", "worker":
				fmt.Println(rambootstrap.NodePolicy())
			case "reconcile", "workload", "capali", "assume-role":
				fmt.Println(rambootstrap.WorkloadReconcilePolicy())
			case "ack-reconcile", "ack":
				fmt.Println(rambootstrap.ACKReconcilePolicy())
			default:
				return fmt.Errorf("unknown policy type %q; choose 'control-plane', 'nodes', 'reconcile', or 'ack-reconcile'", policyType)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&policyType, "type", "control-plane", "Policy type: control-plane | nodes | reconcile | ack-reconcile")
	return cmd
}
