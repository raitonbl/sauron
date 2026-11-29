package cmd

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

// TestNewExportVocabularyCmd drives the command from its flags to its output or file, through the real graph.
func TestNewExportVocabularyCmd(t *testing.T) {
	cfg := writeConfig(t, specTwoEngines)
	// Its secret is one letter, which the mask would hide in the path of the error.
	noToken := newTokenlessConfig(t)
	dir := t.TempDir()
	shown, err := execute(t, newShowVocabularyCmd(build), "--config", cfg, "--format", "json")
	require.NoError(t, err)
	tests := []struct {
		name       string
		args       []string
		wantOut    string
		wantFile   string
		wantInFile func(t *testing.T, content string)
		wantErr    error
		wantMsg    string
	}{
		{name: "stdout without a path", args: []string{"--config", cfg, "--format", "json"}, wantOut: shown},
		{
			name:     "a path writes the file",
			args:     []string{"--config", cfg, "--format", "json", filepath.Join(dir, "v.json")},
			wantFile: filepath.Join(dir, "v.json"),
			wantInFile: func(t *testing.T, content string) {
				var doc map[string]any
				require.NoError(t, json.Unmarshal([]byte(content), &doc))
				assert.Equal(t, "Vocabulary", doc["kind"])
			},
		},
		{
			name:    "a missing folder",
			args:    []string{"--config", noToken, filepath.Join(dir, "out", "v.json")},
			wantErr: fs.ErrNotExist,
			wantMsg: "write " + filepath.Join(dir, "out", "v.json") + ": open " + filepath.Join(dir, "out", "v.json") + ": no such file or directory",
		},
		{name: "an unknown format is refused", args: []string{"--config", cfg, "--format", "html", filepath.Join(dir, "v.html")}, wantErr: usecase.ErrUnknownVocabularyFormat, wantMsg: `unknown format "html": use json or yaml`},
		{name: "two arguments are refused", args: []string{"--config", cfg, "a", "b"}, wantMsg: "accepts at most 1 arg(s), received 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := newExportVocabularyCmd(build)
			c.SilenceUsage = true

			// Act
			r := executeWithErr(t, c, tt.args...)

			// Assert
			if tt.wantMsg != "" {
				assertOneLineError(t, r.errOut, r.err, tt.wantMsg)
				assert.EqualError(t, r.err, tt.wantMsg)
				if tt.wantErr != nil {
					assert.ErrorIs(t, r.err, tt.wantErr)
				}
				return
			}
			require.NoError(t, r.err)
			assert.Equal(t, tt.wantOut, r.out)
			if tt.wantFile != "" {
				content, err := os.ReadFile(tt.wantFile)
				require.NoError(t, err)
				tt.wantInFile(t, string(content))
			}
		})
	}
	_, err = os.Stat(filepath.Join(dir, "v.html"))
	assert.ErrorIs(t, err, fs.ErrNotExist, "a refused format writes no file")
}

func TestExportVocabularyFlags(t *testing.T) {
	// Arrange
	c := newExportVocabularyCmd(build)
	var got []string

	// Act
	c.Flags().VisitAll(func(f *pflag.Flag) { got = append(got, f.Name) })

	// Assert
	assert.ElementsMatch(t, []string{"config", "set", "repository-kind", "engine", "format"}, got)
	assert.Equal(t, "json", c.Flags().Lookup("format").DefValue)
}

// TestExportVocabularyWritesTheShownBytes pins one encoder: show, export to a file and Encode agree byte for byte.
func TestExportVocabularyWritesTheShownBytes(t *testing.T) {
	t.Run("through the real graph", func(t *testing.T) {
		// Arrange
		cfg := writeConfig(t, specTwoEngines)
		path := filepath.Join(t.TempDir(), "v.yaml")

		// Act
		shown, showErr := execute(t, newShowVocabularyCmd(build), "--config", cfg, "--format", "yaml")
		_, exportErr := execute(t, newExportVocabularyCmd(build), "--config", cfg, "--format", "yaml", path)

		// Assert
		require.NoError(t, showErr)
		require.NoError(t, exportErr)
		exported, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, shown, string(exported))
	})
	t.Run("through the sub-functions", func(t *testing.T) {
		// Arrange
		path := filepath.Join(t.TempDir(), "v.yaml")
		out, written := newWriter(t, nil)

		// Act
		showErr := vocabularyWith(t.Context(), out, newVocabularyUseCase(nil), usecase.VocabularyFormatYAML)
		exportErr := exportVocabularyWith(t.Context(), out, newVocabularyUseCase(nil), usecase.VocabularyFormatYAML, path)

		// Assert
		require.NoError(t, showErr)
		require.NoError(t, exportErr)
		exported, err := os.ReadFile(path)
		require.NoError(t, err)
		want := encodedSample(t, usecase.VocabularyFormatYAML)
		assert.Equal(t, want, written.String(), "export to a file writes nothing to the output")
		assert.Equal(t, want, string(exported))
	})
}

func TestExportVocabularyKeepsNoFileOnAFailedEncode(t *testing.T) {
	tests := []struct {
		name    string
		ucErr   error
		format  string
		wantErr error
	}{
		{name: "a use case error", ucErr: errBoom, format: usecase.VocabularyFormatJSON, wantErr: errBoom},
		{name: "an unknown format", format: "html", wantErr: usecase.ErrUnknownVocabularyFormat},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			path := filepath.Join(t.TempDir(), "v.json")
			out, written := newWriter(t, nil)

			// Act
			err := exportVocabularyWith(t.Context(), out, newVocabularyUseCase(tt.ucErr), tt.format, path)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			_, statErr := os.Stat(path)
			assert.ErrorIs(t, statErr, fs.ErrNotExist)
			assert.Empty(t, written.String())
		})
	}
}
