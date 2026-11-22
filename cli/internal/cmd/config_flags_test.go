package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/app/config"
)

func TestConfigFlagsBind(t *testing.T) {
	tests := []struct {
		name      string
		bind      func(f *configFlags, set *pflag.FlagSet)
		args      []string
		want      configFlags
		wantFlags []string
		wantErr   string
	}{
		{name: "no flag changes nothing", bind: bindAll},
		{
			name:      "the source flags",
			bind:      func(f *configFlags, set *pflag.FlagSet) { f.bindSource(set, build) },
			args:      []string{"--config", "hecate.yaml", "--set", "a=1", "--set", "b=2"},
			want:      configFlags{file: "hecate.yaml", set: []string{"a=1", "b=2"}},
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
			name:      "the target flags",
			bind:      func(f *configFlags, set *pflag.FlagSet) { f.bindTarget(set, build) },
			args:      []string{"--repository-kind", "gitlab", "--repository-url", "https://gitlab.local", "--repository-token", "a=b", "--engine", "ci", "--parameter", "v=1", "--parameter", "e=a=b"},
			want:      configFlags{repositoryKind: "gitlab", repositoryURL: "https://gitlab.local", repositoryToken: "a=b", engine: "ci", parameters: []string{"v=1", "e=a=b"}},
			wantFlags: []string{"repository-kind", "repository-url", "repository-token", "engine", "parameter"},
		},
		{
			name:    "a flag the command does not register is unknown",
			bind:    func(f *configFlags, set *pflag.FlagSet) { f.bindEngine(set) },
			args:    []string{"--repository-url", "u"},
			wantErr: "unknown flag: --repository-url",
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
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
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
	assert.Contains(t, set.Lookup("config").Usage, "HECATE_*")
	assert.Contains(t, set.Lookup("repository-token").Usage, "HECATE_REPOSITORY_TOKEN")
	assert.Contains(t, set.Lookup("parameter").Usage, "HECATE_PARAMETER_<NAME>")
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
	dir := t.TempDir()
	file := filepath.Join(dir, "hecate.yaml")
	require.NoError(t, os.WriteFile(file, []byte(testConfigHeader+"spec:\n  repository:\n    kind: gitlab\n    url: https://gitlab.local\n"), 0o600))
	tests := []struct {
		name      string
		flags     configFlags
		needs     []config.Requirement
		wantToken string
		wantErr   string
	}{
		{name: "a configuration without a requirement", flags: configFlags{file: file}},
		{name: "a requirement met by a flag, over the file", flags: configFlags{file: file, repositoryToken: "t"}, needs: []config.Requirement{config.Credentials}, wantToken: "t"},
		{name: "a requirement the configuration does not meet", flags: configFlags{file: file}, needs: []config.Requirement{config.Credentials}, wantErr: "config: invalid: repository: a token is required"},
		{name: "a bad override", flags: configFlags{set: []string{"no-equals"}}, wantErr: `config: override "no-equals" is not key=value`},
		{name: "a missing file", flags: configFlags{file: filepath.Join(dir, "absent.yaml")}, wantErr: "config: read"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("HECATE_REPOSITORY_TOKEN", "")

			// Act
			cfg, err := loadConfig(&cobra.Command{}, build, tt.flags, tt.needs...)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantToken, cfg.Repository.Token)
		})
	}
}
