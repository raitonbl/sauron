package cmd

import (
	"github.com/spf13/pflag"

	"github.com/delfimarime/hecate/cli/internal/app/config"
)

// sourceFlags name where the CLI configuration is read from; every command that reads
// it has them.
type sourceFlags struct {
	file string
	set  []string
}

func (f *sourceFlags) bind(flags *pflag.FlagSet, build config.BuildInfo) {
	flags.StringVar(&f.file, "config", "", "configuration file (YAML); environment variables "+build.EnvPrefix()+"_* override it")
	flags.StringArrayVar(&f.set, "set", nil, "key=value override, repeatable (e.g. --set execution.scenario_timeout=45m)")
}

func (f *sourceFlags) options() []config.Option {
	return []config.Option{config.WithFile(f.file), config.WithOverrides(f.set...)}
}

// engineFlag selects among the configured engines; the commands that check or run
// scenarios have it.
type engineFlag struct {
	name string
}

func (f *engineFlag) bind(flags *pflag.FlagSet) {
	flags.StringVar(&f.name, "engine", "", "name of the configured engine the scenarios run on, over the one marked default")
}

func (f engineFlag) option() config.Option {
	return config.WithEngine(f.name)
}

// targetFlags choose what the scenarios run against; only the commands that run them
// have them.
type targetFlags struct {
	repository repositoryFlags
	engine     engineFlag
	parameters []string
}

// repositoryFlags override the repository of the configuration.
type repositoryFlags struct {
	kind  string
	url   string
	token string
}

func (f *targetFlags) bind(flags *pflag.FlagSet, build config.BuildInfo) {
	f.repository.bindKind(flags)
	flags.StringVar(&f.repository.url, "repository-url", "", "repository URL, over the configuration")
	flags.StringVar(&f.repository.token, "repository-token", "", "repository token, over the configuration; prefer "+build.EnvPrefix()+"_REPOSITORY_TOKEN, which stays out of shell history")
	f.engine.bind(flags)
	flags.StringArrayVar(&f.parameters, "parameter", nil, "test parameter name=value, repeatable, read as {{ .Parameters.name }}; over "+build.EnvPrefix()+"_PARAMETER_<NAME>")
}

// options come after the source flags', so the --repository-* flags win over --set;
// --engine selects among the engines they configure.
func (f *targetFlags) options() []config.Option {
	return []config.Option{config.WithOverrides(f.repository.overrides()...), f.engine.option(), config.WithParameters(f.parameters...)}
}

func (r *repositoryFlags) bindKind(flags *pflag.FlagSet) {
	flags.StringVar(&r.kind, "repository-kind", "", "repository kind (gitlab or github), over the configuration")
}

// overrides are the key=value overrides of the repository flags that were given.
func (r repositoryFlags) overrides() []string {
	var out []string
	for _, o := range []struct{ key, value string }{{"repository.kind", r.kind}, {"repository.url", r.url}, {"repository.token", r.token}} {
		if o.value != "" {
			out = append(out, o.key+"="+o.value)
		}
	}
	return out
}
