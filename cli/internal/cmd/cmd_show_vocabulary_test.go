package cmd

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/raitonbl/sauron/cli/internal/usecase"
	usecasemock "github.com/raitonbl/sauron/cli/internal/usecase/mock"
)

var sampleVocabulary = &usecase.GetVocabularyResult{
	APIVersion: "sauron.raitonbl.github.io/v1alpha1",
	Kind:       "Vocabulary",
	Metadata:   usecase.VocabularyMetadata{CLI: usecase.VocabularyCLI{Version: "0.0.1-SNAPSHOT", Hash: "abc"}, Repository: "gitlab", Engine: "ci"},
	Spec: usecase.VocabularySpec{
		Types:         []usecase.VocabularyType{{Name: "string", Description: "Quoted text", Schema: map[string]any{"type": "string"}, Builtin: true}},
		DynamicValues: []usecase.VocabularyDynamicValue{{Path: ".Git.Branch", Description: "the branch"}},
		Sentences:     []usecase.VocabularySentence{{Keyword: "Given", Text: "a <branch>", Source: "core", Parameters: []usecase.VocabularyParameter{}}},
	},
}

// encodedSample is sampleVocabulary as Encode writes it in format.
func encodedSample(t *testing.T, format string) string {
	t.Helper()
	var b bytes.Buffer
	require.NoError(t, sampleVocabulary.Encode(&b, format))
	return b.String()
}

// newVocabularyUseCase answers the sample, or err.
func newVocabularyUseCase(err error) *usecasemock.MockBasedUseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult] {
	uc := &usecasemock.MockBasedUseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult]{}
	doc := sampleVocabulary
	if err != nil {
		doc = nil
	}
	uc.On("Execute", mock.Anything, usecase.GetVocabularyRequest{}).Return(doc, err).Maybe()
	return uc
}

// TestNewShowVocabularyCmd drives the command from its flags to its output, through the real graph.
func TestNewShowVocabularyCmd(t *testing.T) {
	cfg := writeConfig(t, specTwoEngines)
	missing := filepath.Join(t.TempDir(), "missing.yaml")
	tests := []struct {
		name    string
		args    []string
		wantOut func(t *testing.T, out string)
		wantErr error
		wantMsg string
	}{
		{
			name: "json to the output",
			args: []string{"--config", cfg, "--format", "json"},
			wantOut: func(t *testing.T, out string) {
				var doc map[string]any
				require.NoError(t, json.Unmarshal([]byte(out), &doc))
				assert.Equal(t, "Vocabulary", doc["kind"])
				assert.Equal(t, map[string]any{"cli": map[string]any{"version": "0.0.1-SNAPSHOT", "hash": "abc"}, "repository": "gitlab", "engine": "ci"}, doc["metadata"])
			},
		},
		{
			name: "yaml to the output",
			args: []string{"--config", cfg, "--format", "yaml"},
			wantOut: func(t *testing.T, out string) {
				var doc map[string]any
				require.NoError(t, yaml.Unmarshal([]byte(out), &doc))
				assert.Equal(t, "Vocabulary", doc["kind"])
			},
		},
		{
			name: "no --format is json",
			args: []string{"--config", cfg},
			wantOut: func(t *testing.T, out string) {
				assert.True(t, json.Valid([]byte(out)))
				assert.Contains(t, out, `"kind": "Vocabulary"`)
			},
		},
		{
			name: "--engine selects an engine that is not Git",
			args: []string{"--config", cfg, "--engine", "argo", "--format", "yaml"},
			wantOut: func(t *testing.T, out string) {
				assert.Contains(t, out, "engine: argo")
				assert.NotContains(t, out, "on the merge request")
			},
		},
		{
			name: "--repository-kind overrides the configuration",
			args: []string{"--config", cfg, "--repository-kind", "github", "--format", "yaml"},
			wantOut: func(t *testing.T, out string) {
				assert.Contains(t, out, "repository: github")
			},
		},
		// The configuration does not exist: the format is refused before it is read.
		{name: "an unknown format is refused before anything starts", args: []string{"--config", missing, "--format", "html"}, wantErr: usecase.ErrUnknownVocabularyFormat, wantMsg: `unknown format "html": use json or yaml`},
		{name: "--addr is no flag", args: []string{"--config", cfg, "--addr", "127.0.0.1:0"}, wantMsg: "unknown flag: --addr"},
		{name: "a path argument is refused", args: []string{"--config", cfg, "x"}, wantMsg: `unknown command "x" for "vocabulary"`},
		{name: "no engine", args: []string{"--format", "json"}, wantErr: usecase.ErrVocabularyNoEngine, wantMsg: "the vocabulary depends on the engine; set --engine"},
		{name: "--parameter is unknown", args: []string{"--parameter", "a=b"}, wantMsg: "unknown flag: --parameter"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := newShowVocabularyCmd(build)
			c.SilenceUsage = true

			// Act
			r := executeWithErr(t, c, tt.args...)

			// Assert
			if tt.wantMsg != "" {
				assertOneLineError(t, r.errOut, r.err, tt.wantMsg)
				if tt.wantErr != nil {
					assert.ErrorIs(t, r.err, tt.wantErr)
				}
				assert.Empty(t, r.out)
				return
			}
			require.NoError(t, r.err)
			tt.wantOut(t, r.out)
		})
	}
}

// TestNewShowVocabularyCmdConfiguration checks the command declares no requirement, so a
// repository with no token is fine, and a bad configuration is one error line.
func TestNewShowVocabularyCmdConfiguration(t *testing.T) {
	noToken := newTokenlessConfig(t)
	t.Run("no repository token", func(t *testing.T) {
		// Arrange
		c := newShowVocabularyCmd(build)

		// Act
		out, err := execute(t, c, "--config", noToken, "--format", "json")

		// Assert
		require.NoError(t, err)
		assert.Contains(t, out, `"kind": "Vocabulary"`)
	})
	t.Run("a bad override", func(t *testing.T) {
		// Arrange
		c := newShowVocabularyCmd(build)
		c.SilenceUsage = true

		// Act
		r := executeWithErr(t, c, "--set", "no-equals")

		// Assert
		assertOneLineError(t, r.errOut, r.err, `config: override "no-equals" is not key=value`)
	})
}

func TestShowVocabularyFlags(t *testing.T) {
	// Arrange
	c := newShowVocabularyCmd(build)
	var got []string

	// Act
	c.Flags().VisitAll(func(f *pflag.Flag) { got = append(got, f.Name) })

	// Assert
	assert.ElementsMatch(t, []string{"config", "set", "repository-kind", "engine", "format"}, got)
	assert.Equal(t, "json", c.Flags().Lookup("format").DefValue)
}

func TestVocabularyWith(t *testing.T) {
	tests := []struct {
		name     string
		format   string
		ucErr    error
		writeErr error
		wantOut  bool
		wantErr  error
		wantMsg  string
	}{
		{name: "json is the encoded document", format: usecase.VocabularyFormatJSON, wantOut: true},
		{name: "yaml is the encoded document", format: usecase.VocabularyFormatYAML, wantOut: true},
		{name: "a use case error is returned unchanged", format: usecase.VocabularyFormatJSON, ucErr: errBoom, wantErr: errBoom, wantMsg: errBoom.Error()},
		{name: "the output cannot be written", format: usecase.VocabularyFormatJSON, writeErr: errWrite, wantErr: errWrite, wantMsg: "print vocabulary: broken pipe"},
		{name: "an unknown format", format: "html", wantErr: usecase.ErrUnknownVocabularyFormat, wantMsg: `unknown format "html": use json or yaml`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			uc := newVocabularyUseCase(tt.ucErr)
			out, written := newWriter(t, tt.writeErr)

			// Act
			err := vocabularyWith(t.Context(), out, uc, tt.format)

			// Assert
			uc.AssertNumberOfCalls(t, "Execute", 1)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			if tt.wantOut {
				assert.Equal(t, encodedSample(t, tt.format), written.String())
			}
		})
	}
}
