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

// Package cmd is the root cobra command for clusteralicloudadm.
package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"sigs.k8s.io/cluster-api-provider-alicloud/v2/cmd/clusteralicloudadm/cmd/bootstrap"
	"sigs.k8s.io/cluster-api-provider-alicloud/v2/cmd/clusteralicloudadm/cmd/controller"
)

// Execute runs the root command.
func Execute() {
	if err := rootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func rootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "clusteralicloudadm",
		Short: "Cluster API Provider AliCloud management utility",
		Long: `clusteralicloudadm helps you manage prerequisites for Cluster API Provider AliCloud
(CAPALI) workload clusters, such as RAM roles that ECS instances need to
authenticate to AliCloud APIs without embedding static credentials.

Subcommands:
  bootstrap ram   Create/delete RAM roles for workload nodes (CCM, etc.).
  controller      Zero manager static credentials and roll the controller when
                  using ECS instance RAM role on the management cluster (CAPA-style).

Analogous to clusterawsadm in the AWS provider (CAPA).`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
		SilenceUsage: true,
	}

	cmd.AddCommand(bootstrap.RootCmd())
	cmd.AddCommand(controller.RootCmd())

	return cmd
}
