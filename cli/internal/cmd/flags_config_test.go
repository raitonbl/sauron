package cmd

import (
	"path/filepath"
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestConfigFlagsBind(t *testing.T) {
	tests := []struct {
		name      string
		bind      func(f *configFlags, set *pflag.FlagSet)
		args      []string
		want      configFlags
		wantFlags []string
		wantMsg   string
	}{
		{name: "no flag changes nothing", bind: bindAll},
		{
			name:      "the source flags",
			bind:      func(f *configFlags, set *pflag.FlagSet) { f.bindSource(set, build) },
			args:      []string{"--config", "sauron.yaml", "--set", "a=1", "--set", "b=2"},
			want:      configFlags{file: "sauron.yaml", set: []string{"a=1", "b=2"}},
			wantFlags: []string{"config", "set"},
		},
		{
			name:      "the engine flag",
			bind:      func(f *configFlags, set *pflag.FlagSet) { f.bindEngine(set) },
			args:      []string{"--engine", "argo-prod"},
			want:      configFlags{engine: "argo-prod"},
			wantFlags: []string{"engine"},
		},
		{
			name:      "the repository kind alone",
			bind:      func(f *configFlags, set *pflag.FlagSet) { f.bindRepositoryKind(set) },
			args:      []string{"--repository-kind", "github"},
			want:      configFlags{repositoryKind: "github"},
			wantFlags: []string{"repository-kind"},
		},
		{
			name:      "the repository flags, without --parameter",
			bind:      func(f *configFlags, set *pflag.FlagSet) { f.bindRepository(set, build) },
			args:      []string{"--repository-kind", "github", "--repository-url", "https://github.local", "--repository-token", "t"},
			want:      configFlags{repositoryKind: "github", repositoryURL: "https://github.local", repositoryToken: "t"},
			wantFlags: []string{"repository-kind", "repository-url", "repository-token"},
		},
		{
			name:    "the repository flags do not take --parameter",
			bind:    func(f *configFlags, set *pflag.FlagSet) { f.bindRepository(set, build) },
			args:    []string{"--parameter", "a=b"},
			wantMsg: "unknown flag: --parameter",
		},
		{
			name:      "the target flags",
			bind:      func(f *configFlags, set *pflag.FlagSet) { f.bindTarget(set, build) },
			args:      []string{"--repository-kind", "gitlab", "--repository-url", "https://gitlab.local", "--repository-token", "a=b", "--engine", "ci", "--parameter", "v=1", "--parameter", "e=a=b"},
			want:      configFlags{repositoryKind: "gitlab", repositoryURL: "https://gitlab.local", repositoryToken: "a=b", engine: "ci", parameters: []string{"v=1", "e=a=b"}},
			wantFlags: []string{"repository-kind", "repository-url", "repository-token", "engine", "parameter"},
		},
		{
			name:      "the concurrency flag",
			bind:      func(f *configFlags, set *pflag.FlagSet) { f.bindConcurrency(set) },
			args:      []string{"--concurrency", "4"},
			want:      configFlags{concurrency: 4, hasConcurrencyFlag: true},
			wantFlags: []string{"concurrency"},
		},
		{
			name:      "the concurrency flag defaults to one",
			bind:      func(f *configFlags, set *pflag.FlagSet) { f.bindConcurrency(set) },
			want:      configFlags{concurrency: 1, hasConcurrencyFlag: true},
			wantFlags: []string{"concurrency"},
		},
		{
			name:    "a flag the command does not register is unknown",
			bind:    func(f *configFlags, set *pflag.FlagSet) { f.bindEngine(set) },
			args:    []string{"--repository-url", "u"},
			wantMsg: "unknown flag: --repository-url",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var flags configFlags
			set := pflag.NewFlagSet("test", pflag.ContinueOnError)
			tt.bind(&flags, set)
			registered := map[string]bool{}
			set.VisitAll(func(f *pflag.Flag) { registered[f.Name] = true })

			// Act
			err := set.Parse(tt.args)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, flags)
			for _, name := range tt.wantFlags {
				assert.True(t, registered[name], name)
			}
		})
	}
}

func bindAll(f *configFlags, set *pflag.FlagSet) {
	f.bindSource(set, build)
	f.bindTarget(set, build)
}

func TestConfigFlagsBindUsage(t *testing.T) {
	// Arrange
	var flags configFlags
	set := pflag.NewFlagSet("test", pflag.ContinueOnError)

	// Act
	flags.bindSource(set, build)
	flags.bindTarget(set, build)

	// Assert
	assert.Contains(t, set.Lookup("config").Usage, "SAURON_*")
	assert.Contains(t, set.Lookup("config").Usage, "SAURON_HOME/configuration.yaml")
	assert.Contains(t, set.Lookup("repository-token").Usage, "SAURON_REPOSITORY_TOKEN")
	assert.Contains(t, set.Lookup("parameter").Usage, "SAURON_PARAMETER_<NAME>")
}

func TestConfigFlagsOptions(t *testing.T) {
	tests := []struct {
		name string
		bind func(f *configFlags, set *pflag.FlagSet)
		want int
	}{
		{name: "without --concurrency", bind: bindAll, want: 5},
		{name: "with --concurrency", bind: func(f *configFlags, set *pflag.FlagSet) { bindAll(f, set); f.bindConcurrency(set) }, want: 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var flags configFlags
			tt.bind(&flags, pflag.NewFlagSet("test", pflag.ContinueOnError))

			// Act
			got := flags.options()

			// Assert
			assert.Len(t, got, tt.want)
		})
	}
}

func TestConfigFlagsRepositoryOverrides(t *testing.T) {
	tests := []struct {
		name  string
		flags configFlags
		want  []string
	}{
		{name: "none given"},
		{
			name:  "every repository flag",
			flags: configFlags{repositoryKind: "github", repositoryURL: "https://github.local", repositoryToken: "a=b"},
			want:  []string{"repository.kind=github", "repository.url=https://github.local", "repository.token=a=b"},
		},
		{name: "only the one given", flags: configFlags{repositoryToken: "t"}, want: []string{"repository.token=t"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.flags.repositoryOverrides()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestLoadConfig(t *testing.T) {
	file := writeConfig(t, specGitLab)
	tests := []struct {
		name      string
		flags     configFlags
		needs     []config.Requirement
		wantToken string
		wantMsg   string
	}{
		{name: "a configuration without a requirement", flags: configFlags{file: file}},
		{name: "a requirement met by a flag, over the file", flags: configFlags{file: file, repositoryToken: "t"}, needs: []config.Requirement{config.Credentials}, wantToken: "t"},
		{name: "a requirement the configuration does not meet", flags: configFlags{file: file}, needs: []config.Requirement{config.Credentials}, wantMsg: "config: invalid: repository: a token is required"},
		{name: "a bad override", flags: configFlags{set: []string{"no-equals"}}, wantMsg: `config: override "no-equals" is not key=value`},
		{name: "a missing file", flags: configFlags{file: filepath.Join(filepath.Dir(file), "absent.yaml")}, wantMsg: "config: read"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("SAURON_REPOSITORY_TOKEN", "")

			// Act
			cfg, err := tt.flags.load(build, tt.needs...)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantToken, cfg.Repository.Token)
		})
	}
}

func TestConfigFlagsLoadWebPort(t *testing.T) {
	tests := []struct {
		name     string
		env      string
		args     []string
		wantPort int
		wantMsg  string
	}{
		{name: "the default", wantPort: 7878},
		{name: "the environment over the default", env: "7880", wantPort: 7880},
		{name: "the key over the environment", env: "7880", args: []string{"--set", "web.port=7000"}, wantPort: 7000},
		{name: "--port over the key", env: "7880", args: []string{"--set", "web.port=7000", "--port", "7879"}, wantPort: 7879},
		{name: "--port 0", args: []string{"--port", "0"}, wantMsg: "config: invalid: web.port 0: must be between 1 and 65535"},
		{name: "--port above 65535", args: []string{"--port", "65536"}, wantMsg: "config: invalid: web.port 65536: must be between 1 and 65535"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("SAURON_WEB_PORT", tt.env)
			var flags configFlags
			set := pflag.NewFlagSet("test", pflag.ContinueOnError)
			flags.bindSource(set, build)
			flags.bindPort(set)
			require.NoError(t, set.Parse(append([]string{"--config", writeConfig(t, specGitLab)}, tt.args...)))
			flags.hasPort = set.Changed("port")

			// Act
			cfg, err := flags.load(build)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantPort, cfg.Web.Port)
		})
	}
}
