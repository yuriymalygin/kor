package kor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/yonahd/kor/cmd/kor/crds"
	"github.com/yonahd/kor/cmd/kor/flags"
	"github.com/yonahd/kor/cmd/kor/resources"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kor"
	"github.com/yonahd/kor/pkg/utils"
)

func execName() string {
	n := "kor"
	if strings.HasPrefix(filepath.Base(os.Args[0]), "kubectl-") {
		return "kubectl-" + n
	}

	return n
}

var rootCmd = &cobra.Command{
	Use:   execName(),
	Short: "kor - a CLI to discover unused Kubernetes resources",
	Long: `kor is a CLI to discover unused Kubernetes resources
	kor can currently discover unused configmaps and secrets`,
	Args: cobra.MinimumNArgs(1),
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		flags.FilterOptions.Context = cmd.Context()
		if shouldSkipKubeInitialization(cmd) {
			return nil
		}

		if flags.Opts.ClusterName == "" {
			flags.Opts.ClusterName = core.GetClusterName(flags.Kubeconfig)
		}

		initKindsList()
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		resourceNames := args[0]

		clientset := core.GetKubeClient(flags.Kubeconfig)
		apiExtClient := core.GetAPIExtensionsClient(flags.Kubeconfig)
		dynamicClient := core.GetDynamicClient(flags.Kubeconfig)

		if response, err := kor.GetUnusedMulti(resourceNames, flags.FilterOptions, clientset, apiExtClient, dynamicClient, flags.OutputFormat, flags.Opts); err != nil {
			fmt.Println(err)
		} else {
			utils.PrintLogo(flags.OutputFormat, flags.Opts.ClusterName)
			fmt.Println(response)
		}
	},
}

func init() {
	initFlags()
	initViper()
	addFilterOptionsFlag(rootCmd, flags.FilterOptions)
	rootCmd.AddCommand(resources.Commands()...)
	rootCmd.AddCommand(crds.Commands()...)
}

func initKindsList() {
	// Only initialize if not already done
	if core.ResourceKindList == nil {
		clientset := core.GetKubeClient(flags.Kubeconfig)
		core.ResourceKindList, _ = core.GetResourceKinds(clientset)
	}
}

func initFlags() {
	rootCmd.PersistentFlags().StringVarP(&flags.Kubeconfig, "kubeconfig", "k", "", "Path to kubeconfig file (optional)")
	rootCmd.PersistentFlags().StringVarP(&flags.OutputFormat, "output", "o", "table", "Output format (table, json or yaml)")
	rootCmd.PersistentFlags().StringVar(&flags.Opts.WebhookURL, "slack-webhook-url", "", "Slack webhook URL to send notifications to")
	rootCmd.PersistentFlags().StringVar(&flags.Opts.Channel, "slack-channel", "", "Slack channel to send notifications to, requires --slack-auth-token to be set")
	rootCmd.PersistentFlags().StringVar(&flags.Opts.Token, "slack-auth-token", "", "Slack auth token to send notifications to, requires --slack-channel to be set")
	rootCmd.PersistentFlags().StringVar(&flags.Opts.ClusterName, "cluster-name", "", "Override the cluster name shown in CLI output and Slack notifications")
	rootCmd.PersistentFlags().BoolVar(&flags.Opts.DeleteFlag, "delete", false, "Delete unused resources")
	rootCmd.PersistentFlags().BoolVar(&flags.Opts.NoInteractive, "no-interactive", false, "Do not prompt for confirmation when deleting resources. Be careful when using this flag!")
	rootCmd.PersistentFlags().BoolVarP(&flags.Opts.Verbose, "verbose", "v", false, "Verbose output (print empty namespaces)")
	rootCmd.PersistentFlags().StringVar(&flags.Opts.GroupBy, "group-by", "namespace", "Group output by (namespace, resource)")
	rootCmd.PersistentFlags().BoolVar(&flags.Opts.ShowReason, "show-reason", false, "Print reason resource is considered unused")
}

func initViper() {
	if err := viper.BindEnv("slack-webhook-url", "SLACK_WEBHOOK_URL"); err != nil {
		fmt.Printf("Error binding SLACK_WEBHOOK_URL: %v\n", err)
	}
	if err := viper.BindEnv("slack-auth-token", "SLACK_AUTH_TOKEN"); err != nil {
		fmt.Printf("Error binding SLACK_AUTH_TOKEN: %v\n", err)
	}

	viper.AutomaticEnv()

	if err := viper.BindPFlag("slack-webhook-url", rootCmd.PersistentFlags().Lookup("slack-webhook-url")); err != nil {
		fmt.Printf("Error binding flag --slack-webhook-url: %v\n", err)
	}

	if err := viper.BindPFlag("slack-auth-token", rootCmd.PersistentFlags().Lookup("slack-auth-token")); err != nil {
		fmt.Printf("Error binding flag --slack-auth-token: %v\n", err)
	}

	flags.Opts.WebhookURL = viper.GetString("slack-webhook-url")
	flags.Opts.Token = viper.GetString("slack-auth-token")

	flags.Opts.WebhookURL = os.ExpandEnv(flags.Opts.WebhookURL)
	flags.Opts.Token = os.ExpandEnv(flags.Opts.Token)
}

func Execute() {
	ExecuteContext(context.Background())
}

func ExecuteContext(parent context.Context) {
	if parent == nil {
		parent = context.Background()
	}
	_ = rootCmd.ParseFlags(os.Args)
	if err := flags.FilterOptions.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "Error while validating filter options '%s'", err)
		os.Exit(1)
	}
	flags.FilterOptions.Modify()
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	if err := rootCmd.ExecuteContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "Error while executing your CLI '%s'", err)
		os.Exit(1)
	}
}

func addFilterOptionsFlag(cmd *cobra.Command, opts *filters.Options) {
	cmd.PersistentFlags().StringSliceVarP(&opts.ExcludeLabels, "exclude-labels", "l", opts.ExcludeLabels, "Selector to filter out, Example: --exclude-labels key1=value1,key2=value2. If --include-labels is set, --exclude-labels will be ignored")
	cmd.PersistentFlags().StringVar(&opts.NewerThan, "newer-than", opts.NewerThan, "The maximum age of the resources to be considered unused. This flag cannot be used together with older-than flag. Example: --newer-than=1h2m")
	cmd.PersistentFlags().StringVar(&opts.OlderThan, "older-than", opts.OlderThan, "The minimum age of the resources to be considered unused. This flag cannot be used together with newer-than flag. Example: --older-than=1h2m")
	cmd.PersistentFlags().StringVar(&opts.IncludeLabels, "include-labels", opts.IncludeLabels, "Selector to filter in, Example: --include-labels key1=value1 (currently supports one label)")
	cmd.PersistentFlags().StringSliceVarP(&opts.ExcludeNamespaces, "exclude-namespaces", "e", opts.ExcludeNamespaces, "Namespaces to be excluded, split by commas. Example: --exclude-namespaces ns1,ns2,ns3. If --include-namespaces is set, --exclude-namespaces will be ignored")
	cmd.PersistentFlags().StringSliceVarP(&opts.IncludeNamespaces, "include-namespaces", "n", opts.IncludeNamespaces, "Namespaces to run on, split by commas. Example: --include-namespaces ns1,ns2,ns3. If set, non-namespaced resources will be ignored")
	cmd.PersistentFlags().BoolVar(&opts.IgnoreOwnerReferences, "ignore-owner-references", false, "Skip resources that have ownerReferences set (for all resource types)")
	cmd.PersistentFlags().BoolVar(&opts.SkipNamespaceValidation, "skip-namespace-validation", false, "Skip namespace existence validation (requires --include-namespaces). Use in permission-limited clusters with only Role/RoleBinding")
}

// shouldSkipKubeInitialization determines if a command should skip kubeconfig initialization.
func shouldSkipKubeInitialization(cmd *cobra.Command) bool {
	cmdName := cmd.Name()

	if cmdName == "version" || cmdName == "help" || cmdName == "completion" {
		return true
	}

	if cmd.Parent() != nil && cmd.Parent().Name() == "completion" {
		return true
	}

	shellCompletionCommands := []string{"bash", "zsh", "fish", "powershell"}
	for _, shellCmd := range shellCompletionCommands {
		if cmdName == shellCmd {
			return true
		}
	}

	return false
}
