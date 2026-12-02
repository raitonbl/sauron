package cmd

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

const (
	configurationKeysSchemaPath = "../../api/configuration-keys/v1alpha1/configuration-keys.schema.json"
	configurationKeysSamplePath = "testdata/configuration-keys.yaml"
)

func TestNewExportConfigurationCmd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys.json")
	tests := []struct {
		name  string
		args  []string
		check func(t *testing.T, out string)
	}{
		{
			name:  "json to the output by default",
			check: func(t *testing.T, out string) { assert.Contains(t, out, `"kind": "ConfigurationKeys"`) },
		},
		{
			name:  "yaml to the output",
			args:  []string{"--format", "yaml"},
			check: func(t *testing.T, out string) { assert.Contains(t, out, "kind: ConfigurationKeys\n") },
		},
		{
			name: "a path writes the file and prints nothing",
			args: []string{path},
			check: func(t *testing.T, out string) {
				assert.Empty(t, out)
				content, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Contains(t, string(content), `"kind": "ConfigurationKeys"`)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := newExportConfigurationCmd(build)
			c.SilenceUsage = true

			// Act
			r := executeWithErrOut(t, c, tt.args...)

			// Assert
			require.NoError(t, r.err)
			tt.check(t, r.out)
		})
	}
}

func TestNewExportConfigurationCmdRefuses(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "out", "keys.json")
	tests := []struct {
		name      string
		args      []string
		wantErr   error
		wantMsg   string
		wantUsage bool
	}{
		{name: "an unknown format", args: []string{"--format", "html", filepath.Join(dir, "k.html")}, wantErr: appusecase.ErrUnknownDocumentFormat, wantMsg: `unknown format "html": use json or yaml`, wantUsage: true},
		{name: "two arguments", args: []string{"a", "b"}, wantMsg: "accepts at most 1 arg(s), received 2", wantUsage: true},
		{name: "a configuration file", args: []string{"--config", "sauron.yaml"}, wantMsg: "unknown flag: --config", wantUsage: true},
		{name: "a missing folder", args: []string{missing}, wantErr: fs.ErrNotExist, wantMsg: "write " + missing + ": open " + missing + ": no such file or directory"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := newExportConfigurationCmd(build)
			c.SilenceUsage = true

			// Act
			r := executeWithErrOut(t, c, tt.args...)

			// Assert
			assertOneLineError(t, r.errOut, r.err, tt.wantMsg)
			assert.EqualError(t, r.err, tt.wantMsg)
			assert.Equal(t, tt.wantUsage, IsUsage(r.err))
			if tt.wantErr != nil {
				assert.ErrorIs(t, r.err, tt.wantErr)
			}
		})
	}
	_, err := os.Stat(filepath.Join(dir, "k.html"))
	assert.ErrorIs(t, err, fs.ErrNotExist, "a refused format writes no file")
}

func TestExportConfigurationWritesNoSecretValue(t *testing.T) {
	// Arrange
	t.Setenv("SAURON_REPOSITORY_TOKEN", "canary-token-7f3")
	t.Setenv("SAURON_HTTP_PROXY_PASSWORD", "canary-password-7f3")
	c := newExportConfigurationCmd(build)

	// Act
	out, err := executeCommand(t, c, "--format", "json")

	// Assert
	require.NoError(t, err)
	assert.NotContains(t, out, "canary-token-7f3")
	assert.NotContains(t, out, "canary-password-7f3")
	var doc configurationKeysDocument
	require.NoError(t, json.Unmarshal([]byte(out), &doc))
	assert.Contains(t, doc.Spec.Keys, config.Key{Path: "repository.token", Type: "string", Env: "SAURON_REPOSITORY_TOKEN", Secret: true})
}

func TestConfigurationKeysDocumentFollowsTheSchema(t *testing.T) {
	// Arrange
	out, err := executeCommand(t, newExportConfigurationCmd(build), "--format", "json")
	require.NoError(t, err)

	// Act
	err = validateAgainstSchema(t, configurationKeysSchemaPath, out)

	// Assert
	assert.NoError(t, err)
}

func TestConfigurationKeysSchemaRefusesADefaultOnASecret(t *testing.T) {
	tests := []struct {
		name     string
		document string
		wantMsg  string
	}{
		{name: "a default on a secret", wantMsg: "at '/spec/keys/0': 'not' failed", document: `{"apiVersion":"sauron.raitonbl.github.io/v1alpha1","kind":"ConfigurationKeys","metadata":{"cli":{"version":"","hash":""}},"spec":{"keys":[{"path":"repository.token","type":"string","default":"t","secret":true}]}}`},
		{name: "a secret that is false", wantMsg: "at '/spec/keys/0/secret': value must be true", document: `{"apiVersion":"sauron.raitonbl.github.io/v1alpha1","kind":"ConfigurationKeys","metadata":{"cli":{"version":"","hash":""}},"spec":{"keys":[{"path":"log.level","type":"string","secret":false}]}}`},
		{name: "an unknown type", wantMsg: "at '/spec/keys/0/type'", document: `{"apiVersion":"sauron.raitonbl.github.io/v1alpha1","kind":"ConfigurationKeys","metadata":{"cli":{"version":"","hash":""}},"spec":{"keys":[{"path":"log.level","type":"text"}]}}`},
		{name: "another kind", wantMsg: "at '/kind': value must be 'ConfigurationKeys'", document: `{"apiVersion":"sauron.raitonbl.github.io/v1alpha1","kind":"Configuration","metadata":{"cli":{"version":"","hash":""}},"spec":{"keys":[]}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := validateAgainstSchema(t, configurationKeysSchemaPath, tt.document)

			// Assert
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

// testdata/configuration-keys.yaml is the document of the binary's own keys. Run with -update to rewrite it.
func TestExportConfigurationMatchesTheSample(t *testing.T) {
	// Act
	out, err := executeCommand(t, newExportConfigurationCmd(build), "--format", "yaml")

	// Assert
	require.NoError(t, err)
	assertMatchesSample(t, configurationKeysSamplePath, out)
}
