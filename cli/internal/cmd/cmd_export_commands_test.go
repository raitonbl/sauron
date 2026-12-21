package cmd

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

const (
	commandsSchemaPath = "../../api/commands/v1/commands.schema.json"
	commandsSamplePath = "testdata/commands.yaml"
)

func exportCommandsOfTheRoot(t *testing.T, args ...string) commandOutput {
	t.Helper()
	return executeWithErrOut(t, New(build.Name, build.Version, build.Hash), append([]string{"export", "commands"}, args...)...)
}

func TestNewExportCommandsCmd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commands.json")
	tests := []struct {
		name  string
		args  []string
		check func(t *testing.T, out string)
	}{
		{
			name:  "json to the output by default",
			check: func(t *testing.T, out string) { assert.Contains(t, out, `"kind": "Commands"`) },
		},
		{
			name:  "yaml to the output",
			args:  []string{"--format", "yaml"},
			check: func(t *testing.T, out string) { assert.Contains(t, out, "kind: Commands\n") },
		},
		{
			name: "a path writes the file and prints nothing",
			args: []string{path},
			check: func(t *testing.T, out string) {
				assert.Empty(t, out)
				content, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Contains(t, string(content), `"kind": "Commands"`)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			r := exportCommandsOfTheRoot(t, tt.args...)

			// Assert
			require.NoError(t, r.err)
			tt.check(t, r.out)
		})
	}
}

func TestNewExportCommandsCmdRefuses(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "out", "commands.json")
	tests := []struct {
		name      string
		args      []string
		wantErr   error
		wantMsg   string
		wantUsage bool
	}{
		{name: "an unknown format", args: []string{"--format", "html", filepath.Join(dir, "c.html")}, wantErr: appusecase.ErrUnknownDocumentFormat, wantMsg: `unknown format "html": use json or yaml`, wantUsage: true},
		{name: "two arguments", args: []string{"a", "b"}, wantMsg: "accepts at most 1 arg(s), received 2", wantUsage: true},
		{name: "a missing folder", args: []string{missing}, wantErr: fs.ErrNotExist, wantMsg: "write " + missing + ": open " + missing + ": no such file or directory"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			r := exportCommandsOfTheRoot(t, tt.args...)

			// Assert
			assertOneLineError(t, r.errOut, r.err, tt.wantMsg)
			assert.EqualError(t, r.err, tt.wantMsg)
			assert.Equal(t, tt.wantUsage, (KindOf(r.err) == KindUsage))
			if tt.wantErr != nil {
				assert.ErrorIs(t, r.err, tt.wantErr)
			}
		})
	}
	_, err := os.Stat(filepath.Join(dir, "c.html"))
	assert.ErrorIs(t, err, fs.ErrNotExist, "a refused format writes no file")
}

func TestNewCommandsDocument(t *testing.T) {
	// Arrange
	run := func(*cobra.Command, []string) {}
	root := &cobra.Command{Use: "app", Short: "The app", Run: run}
	root.PersistentFlags().String("config", "", "a file")
	alpha := &cobra.Command{Use: "alpha [path]", Short: "Alpha", Long: "Alpha, at length.", Run: run}
	alpha.Flags().StringP("format", "f", "json", "a format")
	alpha.Flags().StringArray("set", nil, "an override")
	alpha.Flags().String("name", "", "a name")
	alpha.Flags().Int("count", 1, "a count")
	beta := &cobra.Command{Use: "beta", Short: "Beta"}
	beta.AddCommand(&cobra.Command{Use: "child", Short: "Child", Run: run})
	root.AddCommand(
		beta, alpha,
		&cobra.Command{Use: "hidden", Short: "Hidden", Hidden: true, Run: run},
		&cobra.Command{Use: "old", Short: "Old", Deprecated: "use alpha", Run: run},
	)
	root.InitDefaultHelpCmd()
	require.NoError(t, alpha.Flags().Set("format", "yaml"))
	configFlag := flagEntry{Name: "config", Type: "string", Usage: "a file"}

	// Act
	got := newCommandsDocument(root, build)

	// Assert
	assert.Equal(t, exportDocument[commandsSpec]{
		APIVersion: "sauron.raitonbl.github.io/v1",
		Kind:       "Commands",
		Metadata:   exportMetadata{CLI: exportCLI{Version: "1.0.0-SNAPSHOT", Hash: "abc"}},
		Spec: commandsSpec{Commands: []commandEntry{
			{Path: "app", Synopsis: "app [flags]", Short: "The app", Flags: []flagEntry{configFlag}, InheritedFlags: []flagEntry{}},
			{
				Path: "app alpha", Synopsis: "app alpha [path] [flags]", Short: "Alpha", Long: "Alpha, at length.",
				Flags: []flagEntry{
					{Name: "count", Type: "int", Default: "1", Usage: "a count"},
					{Name: "format", Shorthand: "f", Type: "string", Default: "json", Usage: "a format"},
					{Name: "name", Type: "string", Usage: "a name"},
					{Name: "set", Type: "stringArray", Usage: "an override"},
				},
				InheritedFlags: []flagEntry{configFlag},
			},
			{Path: "app beta", Synopsis: "app beta [flags]", Short: "Beta", Flags: []flagEntry{}, InheritedFlags: []flagEntry{configFlag}},
			{Path: "app beta child", Synopsis: "app beta child [flags]", Short: "Child", Flags: []flagEntry{}, InheritedFlags: []flagEntry{configFlag}},
		}},
	}, got)
}

func TestExportCommandsListsEveryCommandOfTheRoot(t *testing.T) {
	// Act
	r := exportCommandsOfTheRoot(t, "--format", "json")

	// Assert
	require.NoError(t, r.err)
	var doc exportDocument[commandsSpec]
	require.NoError(t, json.Unmarshal([]byte(r.out), &doc))
	var paths []string
	for _, c := range doc.Spec.Commands {
		paths = append(paths, c.Path)
	}
	assert.Equal(t, []string{
		"sauron",
		"sauron add",
		"sauron add project",
		"sauron check",
		"sauron completion",
		"sauron completion bash",
		"sauron completion fish",
		"sauron completion powershell",
		"sauron completion zsh",
		"sauron config",
		"sauron config view",
		"sauron describe",
		"sauron describe execution",
		"sauron describe plugin",
		"sauron describe preset",
		"sauron describe project",
		"sauron describe scenario",
		"sauron export",
		"sauron export commands",
		"sauron export configuration",
		"sauron export vocabulary",
		"sauron get",
		"sauron get executions",
		"sauron get features",
		"sauron get groups",
		"sauron get plugins",
		"sauron get presets",
		"sauron get projects",
		"sauron get scenarios",
		"sauron get sentences",
		"sauron get types",
		"sauron get vocabulary",
		"sauron logs",
		"sauron mcp",
		"sauron remove",
		"sauron remove execution",
		"sauron remove project",
		"sauron retry",
		"sauron retry execution",
		"sauron run",
		"sauron serve",
		"sauron show",
		"sauron show vocabulary",
		"sauron stop",
		"sauron stop execution",
		"sauron version",
	}, paths)
}

func TestCommandsDocumentFollowsTheSchema(t *testing.T) {
	// Arrange
	r := exportCommandsOfTheRoot(t, "--format", "json")
	require.NoError(t, r.err)

	// Act
	err := validateAgainstSchema(t, commandsSchemaPath, r.out)

	// Assert
	assert.NoError(t, err)
}

func TestCommandsSchemaRefusesAnotherDocument(t *testing.T) {
	tests := []struct {
		name     string
		document string
		wantMsg  string
	}{
		{name: "a vocabulary", wantMsg: "at '/kind': value must be 'Commands'", document: `{"apiVersion":"sauron.raitonbl.github.io/v1","kind":"Vocabulary","metadata":{"cli":{"version":"","hash":""}},"spec":{"commands":[]}}`},
		{name: "no kind", wantMsg: "missing property 'kind'", document: `{"apiVersion":"sauron.raitonbl.github.io/v1","metadata":{"cli":{"version":"","hash":""}},"spec":{"commands":[]}}`},
		{name: "an unknown key", wantMsg: "additional properties 'extra' not allowed", document: `{"apiVersion":"sauron.raitonbl.github.io/v1","kind":"Commands","metadata":{"cli":{"version":"","hash":""}},"spec":{"commands":[{"path":"a","synopsis":"a","short":"","flags":[],"inheritedFlags":[],"extra":1}]}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := validateAgainstSchema(t, commandsSchemaPath, tt.document)

			// Assert
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

// testdata/commands.yaml is the document of the binary's own commands. Run with -update to rewrite it.
func TestExportCommandsMatchesTheSample(t *testing.T) {
	// Act
	r := exportCommandsOfTheRoot(t, "--format", "yaml")

	// Assert
	require.NoError(t, r.err)
	assertMatchesSample(t, commandsSamplePath, r.out)
}
