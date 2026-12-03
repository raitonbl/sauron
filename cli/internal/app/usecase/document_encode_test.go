package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var sampleDocument = struct {
	Kind string            `json:"kind" yaml:"kind"`
	Spec map[string]string `json:"spec" yaml:"spec"`
}{Kind: "Sample", Spec: map[string]string{"text": "a <b> & c"}}

func TestEncodeDocument(t *testing.T) {
	tests := []struct {
		name   string
		format string
		want   string
	}{
		{name: "json is indented by two and keeps <, > and &", format: DocumentFormatJSON, want: "{\n  \"kind\": \"Sample\",\n  \"spec\": {\n    \"text\": \"a <b> & c\"\n  }\n}\n"},
		{name: "yaml is indented by two", format: DocumentFormatYAML, want: "kind: Sample\nspec:\n  text: a <b> & c\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := EncodeDocument(sampleDocument, tt.format)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
		})
	}
}

func TestEncodeDocumentRefuses(t *testing.T) {
	tests := []struct {
		name    string
		doc     any
		format  string
		wantErr error
		wantMsg string
	}{
		{name: "an unknown format", doc: sampleDocument, format: "html", wantErr: ErrUnknownDocumentFormat, wantMsg: `unknown format "html": use json or yaml`},
		{name: "a value json cannot encode", doc: make(chan int), format: DocumentFormatJSON, wantMsg: "json: json: unsupported type: chan int"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := EncodeDocument(tt.doc, tt.format)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}
			assert.EqualError(t, err, tt.wantMsg)
			assert.Nil(t, got)
		})
	}
}

func TestCheckDocumentFormat(t *testing.T) {
	tests := []struct {
		format  string
		wantErr error
	}{
		{format: "json"},
		{format: "yaml"},
		{format: "", wantErr: ErrUnknownDocumentFormat},
		{format: "html", wantErr: ErrUnknownDocumentFormat},
		{format: "JSON", wantErr: ErrUnknownDocumentFormat},
	}
	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			// Arrange
			format := tt.format

			// Act
			err := CheckDocumentFormat(format)

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.NoError(t, err)
			}
		})
	}
}
