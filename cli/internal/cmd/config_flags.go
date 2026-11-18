package cmd

import (
	"github.com/spf13/pflag"

	"github.com/delfimarime/hecate/cli/internal/config"
)

// configFlags are the flags of every command that reads the CLI configuration.
type configFlags struct {
	file string
	set  []string
}

func (f *configFlags) bind(flags *pflag.FlagSet, build config.BuildInfo) {
	flags.StringVar(&f.file, "config", "", "configuration file (YAML); environment variables "+build.EnvPrefix()+"_* override it")
	flags.StringArrayVar(&f.set, "set", nil, "key=value override, repeatable (e.g. --set execution.job_timeout=10m)")
}

// options are the configuration sources the flags name, handed to the graph.
func (f *configFlags) options() []config.Option {
	return []config.Option{config.WithFile(f.file), config.WithOverrides(f.set...)}
}
