package cmd

import (
	"strconv"

	"github.com/spf13/pflag"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

type configFlags struct {
	file               string
	set                []string
	engine             string
	repositoryKind     string
	repositoryURL      string
	repositoryToken    string
	parameters         []string
	concurrency        int
	hasConcurrencyFlag bool
	port               int
	hasPort            bool
	home               string
}

func (f *configFlags) bindSource(flags *pflag.FlagSet, build config.BuildInfo) {
	f.bindFile(flags, build)
	flags.StringArrayVar(&f.set, "set", nil, "key=value override, repeatable (e.g. --set execution.scenario_timeout=45m)")
}

func (f *configFlags) bindFile(flags *pflag.FlagSet, build config.BuildInfo) {
	flags.StringVar(&f.file, "config", "", "configuration file, YAML or JSON (default "+build.EnvPrefix()+"_HOME/configuration.yaml, else .json); environment variables "+build.EnvPrefix()+"_* override it")
}

func (f *configFlags) bindHome(flags *pflag.FlagSet, build config.BuildInfo) {
	flags.StringVar(&f.home, "home", "", "Sauron home, which holds its projects, executions and plugins (default "+build.EnvPrefix()+"_HOME, else ~/.sauron)")
}

func (f *configFlags) bindEngine(flags *pflag.FlagSet) {
	flags.StringVar(&f.engine, "engine", "", "name of the configured engine the scenarios run on, over the one marked default")
}

func (f *configFlags) bindRepositoryKind(flags *pflag.FlagSet) {
	flags.StringVar(&f.repositoryKind, "repository-kind", "", "repository kind (gitlab or github), over the configuration")
}

func (f *configFlags) bindRepository(flags *pflag.FlagSet, build config.BuildInfo) {
	f.bindRepositoryKind(flags)
	flags.StringVar(&f.repositoryURL, "repository-url", "", "repository URL, over the configuration")
	flags.StringVar(&f.repositoryToken, "repository-token", "", "repository token, over the configuration; prefer "+build.EnvPrefix()+"_REPOSITORY_TOKEN, which stays out of shell history")
}

func (f *configFlags) bindTarget(flags *pflag.FlagSet, build config.BuildInfo) {
	f.bindRepository(flags, build)
	f.bindEngine(flags)
	flags.StringArrayVar(&f.parameters, "parameter", nil, "test parameter name=value, repeatable, read as {{ .Parameters.name }}; over "+build.EnvPrefix()+"_PARAMETER_<NAME>")
}

func (f *configFlags) bindConcurrency(flags *pflag.FlagSet) {
	flags.IntVar(&f.concurrency, "concurrency", 1, "the most scenarios that run at once, at most the machine's logical CPUs")
	f.hasConcurrencyFlag = true
}

func (f *configFlags) bindPort(flags *pflag.FlagSet) {
	flags.IntVar(&f.port, "port", config.DefaultWebPort, "the port of 127.0.0.1 the web app listens on, over web.port")
}

// The --repository-* and --port flags come after --set, so they win over it. hasPort is set once the flags are
// parsed: an unset --port leaves web.port alone.
func (f configFlags) options() []config.Option {
	opts := []config.Option{
		config.WithHome(f.home),
		config.WithFile(f.file),
		config.WithOverrides(f.set...),
		config.WithOverrides(f.repositoryOverrides()...),
		config.WithEngine(f.engine),
		config.WithParameters(f.parameters...),
	}
	if f.hasPort {
		opts = append(opts, config.WithOverrides("web.port="+strconv.Itoa(f.port)))
	}
	if f.hasConcurrencyFlag {
		opts = append(opts, config.WithConcurrency(f.concurrency))
	}
	return opts
}

func (f configFlags) repositoryOverrides() []string {
	var out []string
	for _, o := range []struct{ key, value string }{{"repository.kind", f.repositoryKind}, {"repository.url", f.repositoryURL}, {"repository.token", f.repositoryToken}} {
		if o.value != "" {
			out = append(out, o.key+"="+o.value)
		}
	}
	return out
}

// The configuration is loaded before the graph, so its failure is the command's own error, with no event log of the
// graph's; a configuration that does not load is an error of Sauron's, not of the command line.
func (f *configFlags) load(build config.BuildInfo, needs ...config.Requirement) (config.Configuration, error) {
	cfg, err := config.Load(build.EnvPrefix(), f.options()...)
	if err != nil {
		return config.Configuration{}, asErrored(err)
	}
	if err := cfg.Require(needs...); err != nil {
		return config.Configuration{}, asErrored(err)
	}
	return cfg, nil
}
