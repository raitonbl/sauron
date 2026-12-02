package usecase

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

var sampleVocabulary = &Vocabulary{
	APIVersion: "sauron.raitonbl.github.io/v1",
	Kind:       "Vocabulary",
	Metadata:   VocabularyMetadata{CLI: VocabularyCLI{Version: "1.0.0-SNAPSHOT", Hash: "abc"}, Repository: "gitlab", Engine: "ci"},
	Spec: VocabularySpec{
		Types:         []VocabularyType{{Name: "string", Description: "Quoted text", Schema: map[string]any{"type": "string"}, Examples: []string{"main"}, Builtin: true}},
		DynamicValues: []VocabularyDynamicValue{{Path: ".Git.Branch", Description: "the branch"}},
		Sentences:     []VocabularySentence{{Keyword: "Given", Text: "a <branch> & more", Source: "core", Parameters: []VocabularyParameter{}}},
	},
}

func TestVocabularyEncode(t *testing.T) {
	tests := []struct {
		name    string
		format  string
		check   func(t *testing.T, out string)
		wantErr error
		wantMsg string
	}{
		{
			name:   "json is indented by two",
			format: appusecase.DocumentFormatJSON,
			check: func(t *testing.T, out string) {
				assert.Contains(t, out, "{\n  \"apiVersion\": \"sauron.raitonbl.github.io/v1\",\n")
				assert.Contains(t, out, "\n    \"cli\": {\n      \"version\": \"1.0.0-SNAPSHOT\",")
				var doc Vocabulary
				require.NoError(t, json.Unmarshal([]byte(out), &doc))
				assert.Equal(t, *sampleVocabulary, doc)
			},
		},
		{
			name:   "json does not escape HTML",
			format: appusecase.DocumentFormatJSON,
			check: func(t *testing.T, out string) {
				assert.Contains(t, out, `"text": "a <branch> & more"`)
			},
		},
		{
			name:   "yaml is indented by two",
			format: appusecase.DocumentFormatYAML,
			check: func(t *testing.T, out string) {
				assert.Contains(t, out, "spec:\n  types:\n    - name: string\n")
				assert.Contains(t, out, "metadata:\n  cli:\n    version: 1.0.0-SNAPSHOT\n")
				var doc Vocabulary
				require.NoError(t, yaml.Unmarshal([]byte(out), &doc))
				assert.Equal(t, *sampleVocabulary, doc)
			},
		},
		{
			name:    "an unknown format is refused",
			format:  "html",
			check:   func(t *testing.T, out string) { assert.Empty(t, out) },
			wantErr: appusecase.ErrUnknownDocumentFormat,
			wantMsg: `encode vocabulary: unknown format "html": use json or yaml`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := sampleVocabulary.Encode(tt.format)

			// Assert
			if tt.wantMsg != "" {
				require.ErrorIs(t, err, tt.wantErr)
				assert.EqualError(t, err, tt.wantMsg)
			} else {
				require.NoError(t, err)
			}
			if tt.check != nil {
				tt.check(t, string(got))
			}
		})
	}
}
