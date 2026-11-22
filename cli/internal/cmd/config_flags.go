package cmd

import (
	"github.com/spf13/afero"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

// configFlags are the flags that shape the configuration. A command registers only the
// ones it uses, through the bind methods; the rest stay empty and change nothing.
type configFlags struct {
	file            string
	set             []string
	engine          string
	repositoryKind  string
	repositoryURL   string
	repositoryToken string
	parameters      []string
}

// bindSource adds where the configuration is read from.
func (f *configFlags) bindSource(flags *pflag.FlagSet, build config.BuildInfo) {
	flags.StringVar(&f.file, "config", "", "configuration file (YAML); environment variables "+build.EnvPrefix()+"_* override it")
	flags.StringArrayVar(&f.set, "set", nil, "key=value override, repeatable (e.g. --set execution.scenario_timeout=45m)")
}

// bindEngine adds the choice among the configured engines.
func (f *configFlags) bindEngine(flags *pflag.FlagSet) {
	flags.StringVar(&f.engine, "engine", "", "name of the configured engine the scenarios run on, over the one marked default")
}

// bindRepositoryKind adds the repository kind alone, for a command that calls no service.
func (f *configFlags) bindRepositoryKind(flags *pflag.FlagSet) {
	flags.StringVar(&f.repositoryKind, "repository-kind", "", "repository kind (gitlab or github), over the configuration")
}

// bindTarget adds what the scenarios run against: the repository, the engine and the
// test parameters.
func (f *configFlags) bindTarget(flags *pflag.FlagSet, build config.BuildInfo) {
	f.bindRepositoryKind(flags)
	flags.StringVar(&f.repositoryURL, "repository-url", "", "repository URL, over the configuration")
	flags.StringVar(&f.repositoryToken, "repository-token", "", "repository token, over the configuration; prefer "+build.EnvPrefix()+"_REPOSITORY_TOKEN, which stays out of shell history")
	f.bindEngine(flags)
	flags.StringArrayVar(&f.parameters, "parameter", nil, "test parameter name=value, repeatable, read as {{ .Parameters.name }}; over "+build.EnvPrefix()+"_PARAMETER_<NAME>")
}

// options put the --repository-* flags after --set, so they win over it; --engine
// selects among the engines both configure.
func (f configFlags) options() []config.Option {
	return []config.Option{
		config.WithFile(f.file),
		config.WithOverrides(f.set...),
		config.WithOverrides(f.repositoryOverrides()...),
		config.WithEngine(f.engine),
		config.WithParameters(f.parameters...),
	}
}

// repositoryOverrides are the key=value overrides of the repository flags that were given.
func (f configFlags) repositoryOverrides() []string {
	var out []string
	for _, o := range []struct{ key, value string }{{"repository.kind", f.repositoryKind}, {"repository.url", f.repositoryURL}, {"repository.token", f.repositoryToken}} {
		if o.value != "" {
			out = append(out, o.key+"="+o.value)
		}
	}
	return out
}

// loadConfig loads the configuration from the flags, the environment and the file, and
// checks what the command needs of it. The configuration is loaded before the graph,
// so its failure is the command's own error, with no event log of the graph's.
func loadConfig(_ *cobra.Command, build config.BuildInfo, f configFlags, needs ...config.Requirement) (config.Configuration, error) {
	cfg, err := config.Load(afero.NewOsFs(), build.EnvPrefix(), f.options()...)
	if err != nil {
		return config.Configuration{}, err
	}
	if err := cfg.Require(needs...); err != nil {
		return config.Configuration{}, err
	}
	return cfg, nil
}
