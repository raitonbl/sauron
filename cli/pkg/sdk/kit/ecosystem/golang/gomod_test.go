package golang

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/ecosystem/manifest"
)

const goMod = `module example.com/api

// the language version
go 1.22

require example.com/lib v1.0.0
`

func TestVersion(t *testing.T) {
	tests := []struct {
		name    string
		content string
		version string
		want    string
		wantErr error
	}{
		{
			name: "the go directive, comments kept", content: goMod, version: "1.24",
			want: "module example.com/api\n\n// the language version\ngo 1.24\n\nrequire example.com/lib v1.0.0\n",
		},
		{name: "an invalid version", content: goMod, version: "one", wantErr: manifest.ErrInvalid},
		{name: "not a go.mod", content: "module", version: "1.24", wantErr: manifest.ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			content := []byte(tt.content)

			// Act
			got, err := Version.Edit(content, tt.version)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, string(got))
		})
	}
}

func TestToolchain(t *testing.T) {
	tests := []struct {
		name    string
		content string
		version string
		want    string
		wantErr error
	}{
		{
			name: "added when absent", content: goMod, version: "go1.24.2",
			want: "module example.com/api\n\n// the language version\ngo 1.22\n\ntoolchain go1.24.2\n\nrequire example.com/lib v1.0.0\n",
		},
		{name: "an invalid name", content: goMod, version: "1.24.2", wantErr: manifest.ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			content := []byte(tt.content)

			// Act
			got, err := Toolchain.Edit(content, tt.version)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, string(got))
		})
	}
}
