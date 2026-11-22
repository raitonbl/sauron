package cmd

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSourceFlagsBind(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantFile string
		wantSet  []string
	}{
		{name: "no flag reads no file and overrides nothing"},
		{name: "--config names the file", args: []string{"--config", "hecate.yaml"}, wantFile: "hecate.yaml"},
		{name: "--set repeats, in order", args: []string{"--set", "a=1", "--set", "b=2"}, wantSet: []string{"a=1", "b=2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var flags sourceFlags
			set := pflag.NewFlagSet("test", pflag.ContinueOnError)
			flags.bind(set, build)

			// Act
			err := set.Parse(tt.args)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.wantFile, flags.file)
			assert.Equal(t, tt.wantSet, flags.set)
			assert.Len(t, flags.options(), 2, "the file and the overrides")
			assert.Contains(t, set.Lookup("config").Usage, "HECATE_*")
		})
	}
}

func TestTargetFlagsBind(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		wantRepository []string
		wantEngine     string
		wantParameters []string
	}{
		{name: "no flag overrides nothing"},
		{
			name:           "--repository-* override the repository",
			args:           []string{"--repository-kind", "github", "--repository-url", "https://github.local", "--repository-token", "a=b"},
			wantRepository: []string{"repository.kind=github", "repository.url=https://github.local", "repository.token=a=b"},
		},
		{name: "only the repository flags given", args: []string{"--repository-token", "t"}, wantRepository: []string{"repository.token=t"}},
		{name: "--engine names the engine", args: []string{"--engine", "argo-prod"}, wantEngine: "argo-prod"},
		{name: "--parameter repeats, in order", args: []string{"--parameter", "version=1.2.3", "--parameter", "env=a=b"}, wantParameters: []string{"version=1.2.3", "env=a=b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var flags targetFlags
			set := pflag.NewFlagSet("test", pflag.ContinueOnError)
			flags.bind(set, build)

			// Act
			err := set.Parse(tt.args)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.wantRepository, flags.repository.overrides())
			assert.Equal(t, tt.wantEngine, flags.engine.name)
			assert.Equal(t, tt.wantParameters, flags.parameters)
			assert.Len(t, flags.options(), 3, "the repository flags, the engine and the parameters")
		})
	}
}
