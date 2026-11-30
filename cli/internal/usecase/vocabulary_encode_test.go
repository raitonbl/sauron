package usecase

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

var sampleVocabulary = &Vocabulary{
	APIVersion: "sauron.raitonbl.github.io/v1alpha1",
	Kind:       "Vocabulary",
	Metadata:   VocabularyMetadata{CLI: VocabularyCLI{Version: "0.0.1-SNAPSHOT", Hash: "abc"}, Repository: "gitlab", Engine: "ci"},
	Spec: VocabularySpec{
		Types:         []VocabularyType{{Name: "string", Description: "Quoted text", Schema: map[string]any{"type": "string"}, Builtin: true}},
		DynamicValues: []VocabularyDynamicValue{{Path: ".Git.Branch", Description: "the branch"}},
		Sentences:     []VocabularySentence{{Keyword: "Given", Text: "a <branch> & more", Source: "core", Parameters: []VocabularyParameter{}}},
	},
}

var errWrite = errors.New("broken pipe")

func TestVocabularyEncode(t *testing.T) {
	writesTo := func(w *MockBasedWriter, out *bytes.Buffer) { w.On("Write", mock.Anything).Return(out.Write) }
	failing := func(w *MockBasedWriter, _ *bytes.Buffer) { w.On("Write", mock.Anything).Return(0, errWrite) }
	tests := []struct {
		name    string
		format  string
		setup   func(w *MockBasedWriter, out *bytes.Buffer)
		check   func(t *testing.T, out string)
		wantErr error
		wantMsg string
	}{
		{
			name:   "json is indented by two",
			setup:  writesTo,
			format: VocabularyFormatJSON,
			check: func(t *testing.T, out string) {
				assert.Contains(t, out, "{\n  \"apiVersion\": \"sauron.raitonbl.github.io/v1alpha1\",\n")
				assert.Contains(t, out, "\n    \"cli\": {\n      \"version\": \"0.0.1-SNAPSHOT\",")
				var doc Vocabulary
				require.NoError(t, json.Unmarshal([]byte(out), &doc))
				assert.Equal(t, *sampleVocabulary, doc)
			},
		},
		{
			name:   "json does not escape HTML",
			setup:  writesTo,
			format: VocabularyFormatJSON,
			check: func(t *testing.T, out string) {
				assert.Contains(t, out, `"text": "a <branch> & more"`)
			},
		},
		{
			name:   "yaml is indented by two",
			setup:  writesTo,
			format: VocabularyFormatYAML,
			check: func(t *testing.T, out string) {
				assert.Contains(t, out, "spec:\n  types:\n    - name: string\n")
				assert.Contains(t, out, "metadata:\n  cli:\n    version: 0.0.1-SNAPSHOT\n")
				var doc Vocabulary
				require.NoError(t, yaml.Unmarshal([]byte(out), &doc))
				assert.Equal(t, *sampleVocabulary, doc)
			},
		},
		{
			name:    "an unknown format is refused",
			setup:   writesTo,
			format:  "html",
			check:   func(t *testing.T, out string) { assert.Empty(t, out) },
			wantErr: ErrUnknownVocabularyFormat,
			wantMsg: `unknown format "html": use json or yaml`,
		},
		{
			name:    "a writer that fails",
			format:  VocabularyFormatJSON,
			setup:   failing,
			wantErr: errWrite,
			wantMsg: "encode vocabulary: broken pipe",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var out bytes.Buffer
			w := &MockBasedWriter{}
			tt.setup(w, &out)

			// Act
			err := sampleVocabulary.Encode(w, tt.format)

			// Assert
			if tt.wantMsg != "" {
				require.ErrorIs(t, err, tt.wantErr)
				assert.EqualError(t, err, tt.wantMsg)
			} else {
				require.NoError(t, err)
			}
			if tt.check != nil {
				tt.check(t, out.String())
			}
		})
	}
}

func TestCheckVocabularyFormat(t *testing.T) {
	tests := []struct {
		format  string
		wantErr error
	}{
		{format: "json"},
		{format: "yaml"},
		{format: "", wantErr: ErrUnknownVocabularyFormat},
		{format: "html", wantErr: ErrUnknownVocabularyFormat},
		{format: "JSON", wantErr: ErrUnknownVocabularyFormat},
	}
	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			// Arrange
			format := tt.format

			// Act
			err := CheckVocabularyFormat(format)

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.NoError(t, err)
			}
		})
	}
}
