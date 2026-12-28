package crds

import "github.com/spf13/cobra"

// commands is filled by the init function of each command file in this package.
var commands []*cobra.Command

// Commands returns the subcommands that find unused CRD-backed resources.
func Commands() []*cobra.Command {
	return commands
}
