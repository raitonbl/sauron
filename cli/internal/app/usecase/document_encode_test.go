package usecase

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	usecasemock "github.com/raitonbl/sauron/cli/internal/app/usecase/mock"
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
			// Arrange
			var out bytes.Buffer

			// Act
			err := EncodeDocument(&out, sampleDocument, tt.format)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, out.String())
		})
	}
}

func TestEncodeDocumentRefuses(t *testing.T) {
	tests := []struct {
		name    string
		format  string
		setup   func(w *usecasemock.MockBasedWriter)
		wantErr error
	}{
		{name: "an unknown format writes nothing", format: "html", setup: func(*usecasemock.MockBasedWriter) {}, wantErr: ErrUnknownDocumentFormat},
		{name: "a json write error", format: DocumentFormatJSON, setup: func(w *usecasemock.MockBasedWriter) { w.On("Write", mock.Anything).Return(0, errWrite) }, wantErr: errWrite},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w := &usecasemock.MockBasedWriter{}
			tt.setup(w)

			// Act
			err := EncodeDocument(w, sampleDocument, tt.format)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			w.AssertExpectations(t)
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
