package cmd

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigFlagsBind(t *testing.T) {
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
			var flags configFlags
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
