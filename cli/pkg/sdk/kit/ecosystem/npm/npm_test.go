package npm

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/ecosystem/manifest"
)

const packageJSON = `{
  "name": "web",
  "scripts": { "version": "echo nested" },
  "config": [{ "version": "0.0.1" }],
  "version":   "1.0.0",
  "private": true
}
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
			name: "only the top-level version", content: packageJSON, version: "1.2.0",
			want: `{
  "name": "web",
  "scripts": { "version": "echo nested" },
  "config": [{ "version": "0.0.1" }],
  "version":   "1.2.0",
  "private": true
}
`,
		},
		{name: "no version", content: `{"name": "web"}`, version: "1.2.0", wantErr: manifest.ErrNoVersion},
		{name: "a version that is not a string", content: `{"version": 1}`, version: "1.2.0", wantErr: manifest.ErrInvalid},
		{name: "not an object", content: `[]`, version: "1.2.0", wantErr: manifest.ErrInvalid},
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
