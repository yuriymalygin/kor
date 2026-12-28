// Package flags holds the values of the global command-line flags, so commands in
// different packages can share them. The root command binds and validates them.
package flags

import (
	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

var (
	OutputFormat  string
	Kubeconfig    string
	Opts          common.Opts
	FilterOptions = &filters.Options{}
)
