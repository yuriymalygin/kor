package resources

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/flags"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/kor/resources"
	"github.com/yonahd/kor/pkg/utils"
)

var deployCmd = &cobra.Command{
	Use:     "deployment",
	Aliases: []string{"deploy", "deployments"},
	Short:   "Gets unused deployments",
	Args:    cobra.ExactArgs(0),
	Run: func(cmd *cobra.Command, args []string) {
		clientset := core.GetKubeClient(flags.Kubeconfig)

		if response, err := resources.GetUnusedDeployments(flags.FilterOptions, clientset, flags.OutputFormat, flags.Opts); err != nil {
			fmt.Println(err)
		} else {
			utils.PrintLogo(flags.OutputFormat, flags.Opts.ClusterName)
			fmt.Println(response)
		}
	},
}

func init() {
	commands = append(commands, deployCmd)
}
