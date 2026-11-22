package cmd

import (
	"slices"

	"github.com/spf13/pflag"

	"github.com/delfimarime/hecate/cli/internal/app/config"
)

// configFlags are the flags of every command that reads the CLI configuration.
type configFlags struct {
	file       string
	set        []string
	repository repositoryFlags
	engine     string
	parameters []string
}

// repositoryFlags override the repository of the configuration.
type repositoryFlags struct {
	kind  string
	url   string
	token string
}

func (f *configFlags) bind(flags *pflag.FlagSet, build config.BuildInfo) {
	flags.StringVar(&f.file, "config", "", "configuration file (YAML); environment variables "+build.EnvPrefix()+"_* override it")
	flags.StringArrayVar(&f.set, "set", nil, "key=value override, repeatable (e.g. --set execution.scenario_timeout=45m)")
	flags.StringVar(&f.repository.kind, "repository-kind", "", "repository kind (gitlab or github), over the configuration")
	flags.StringVar(&f.repository.url, "repository-url", "", "repository URL, over the configuration")
	flags.StringVar(&f.repository.token, "repository-token", "", "repository token, over the configuration; prefer "+build.EnvPrefix()+"_REPOSITORY_TOKEN, which stays out of shell history")
	flags.StringVar(&f.engine, "engine", "", "name of the configured engine the scenarios run on, over the one marked default")
	flags.StringArrayVar(&f.parameters, "parameter", nil, "test parameter name=value, repeatable, read as {{ .Parameters.name }}; over "+build.EnvPrefix()+"_PARAMETER_<NAME>")
}

// options are the configuration sources the flags name, handed to the graph. The
// --repository-* flags come last, so they win over --set; --engine selects among the
// engines they configure.
func (f *configFlags) options() []config.Option {
	return []config.Option{
		config.WithFile(f.file), config.WithOverrides(f.set...), config.WithOverrides(f.repository.overrides()...), config.WithEngine(f.engine),
		config.WithParameters(f.parameters...),
	}
}

// overrides are the key=value overrides of the repository flags that were given.
func (r repositoryFlags) overrides() []string {
	var out []string
	for key, value := range map[string]string{"repository.kind": r.kind, "repository.url": r.url, "repository.token": r.token} {
		if value != "" {
			out = append(out, key+"="+value)
		}
	}
	slices.Sort(out)
	return out
}
