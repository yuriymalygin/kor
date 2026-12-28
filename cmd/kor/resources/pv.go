package resources

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/flags"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/kor/resources"
	"github.com/yonahd/kor/pkg/utils"
)

var pvCmd = &cobra.Command{
	Use:     "persistentvolume",
	Aliases: []string{"pv", "persistentvolumes"},
	Short:   "Gets unused pvs",
	Args:    cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		clientset := core.GetKubeClient(flags.Kubeconfig)

		if response, err := resources.GetUnusedPvs(flags.FilterOptions, clientset, flags.OutputFormat, flags.Opts); err != nil {
			fmt.Println(err)
		} else {
			utils.PrintLogo(flags.OutputFormat, flags.Opts.ClusterName)
			fmt.Println(response)
		}

	},
}

func init() {
	commands = append(commands, pvCmd)
}
