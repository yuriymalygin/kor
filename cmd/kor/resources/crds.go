package resources

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/flags"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/kor/resources"
	"github.com/yonahd/kor/pkg/utils"
)

var crdCmd = &cobra.Command{
	Use:     "customresourcedefinition",
	Aliases: []string{"crd", "crds", "customresourcedefinitions"},
	Short:   "Gets unused crds",
	Args:    cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		apiExtClient := core.GetAPIExtensionsClient(flags.Kubeconfig)
		dynamicClient := core.GetDynamicClient(flags.Kubeconfig)

		if response, err := resources.GetUnusedCrds(flags.FilterOptions, apiExtClient, dynamicClient, flags.OutputFormat, flags.Opts); err != nil {
			fmt.Println(err)
		} else {
			utils.PrintLogo(flags.OutputFormat, flags.Opts.ClusterName)
			fmt.Println(response)
		}

	},
}

func init() {
	commands = append(commands, crdCmd)
}
