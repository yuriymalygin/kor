package resources

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/flags"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/kor/resources"
	"github.com/yonahd/kor/pkg/utils"
)

var clusterRoleCmd = &cobra.Command{
	Use:     "clusterrole",
	Aliases: []string{"clusterroles"},
	Short:   "Gets unused cluster roles",
	Args:    cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		clientset := core.GetKubeClient(flags.Kubeconfig)

		if response, err := resources.GetUnusedClusterRoles(flags.FilterOptions, clientset, flags.OutputFormat, flags.Opts); err != nil {
			fmt.Println(err)
		} else {
			utils.PrintLogo(flags.OutputFormat, flags.Opts.ClusterName)
			fmt.Println(response)
		}
	},
}

func init() {
	commands = append(commands, clusterRoleCmd)
}
