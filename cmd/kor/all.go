package kor

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/flags"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/kor"
	"github.com/yonahd/kor/pkg/utils"
)

var allCmd = &cobra.Command{
	Use:   "all",
	Short: "Gets unused resources",
	Args:  cobra.ExactArgs(0),
	Run: func(cmd *cobra.Command, args []string) {
		clientset := core.GetKubeClient(flags.Kubeconfig)
		apiExtClient := core.GetAPIExtensionsClient(flags.Kubeconfig)
		dynamicClient := core.GetDynamicClient(flags.Kubeconfig)
		kor.SetNamespacedFlagState(cmd.Flags().Changed("namespaced"))

		if response, err := kor.GetUnusedAll(flags.FilterOptions, clientset, apiExtClient, dynamicClient, flags.OutputFormat, flags.Opts); err != nil {
			fmt.Println(err)
		} else {
			utils.PrintLogo(flags.OutputFormat, flags.Opts.ClusterName)
			fmt.Println(response)
		}
	},
}

func init() {
	allCmd.Flags().BoolVar(&flags.Opts.Namespaced, "namespaced", true, "If false, non-namespaced resources will be returned, otherwise returning namespaced resources by default. If not used, both are returned")
	allCmd.Flags().BoolVar(&flags.Opts.IncludeCRDs, "include-crds", false, "Also find unused CRD-backed resources (e.g. ServiceMonitor)")
	rootCmd.AddCommand(allCmd)
}
