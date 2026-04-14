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

// Package bootstrap contains the `clusteralicloudadm bootstrap` subcommand.
package bootstrap

import (
	"github.com/spf13/cobra"

	"sigs.k8s.io/cluster-api-provider-alicloud/v2/cmd/clusteralicloudadm/cmd/bootstrap/ram"
)

// RootCmd returns the bootstrap subcommand.
func RootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "bootstrap [command]",
		Short: "Manage CAPALI bootstrap prerequisites",
		Long: `Manage prerequisites for Cluster API Provider AliCloud workload clusters.

Currently supports bootstrapping RAM roles that ECS instances use to obtain
short-lived STS credentials from the instance metadata service, eliminating
the need for static AccessKey/SecretKey in workload cluster ConfigMaps.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(ram.RootCmd())

	return cmd
}
