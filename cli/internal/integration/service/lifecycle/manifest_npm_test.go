package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const packageJSON = `{
  "name": "web",
  "scripts": { "version": "echo nested" },
  "config": [{ "version": "0.0.1" }],
  "version":   "1.0.0",
  "private": true
}
`

func TestNPMVersion(t *testing.T) {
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
		{name: "no version", content: `{"name": "web"}`, version: "1.2.0", wantErr: ErrNoManifestVersion},
		{name: "a version that is not a string", content: `{"version": 1}`, version: "1.2.0", wantErr: ErrInvalidManifest},
		{name: "not an object", content: `[]`, version: "1.2.0", wantErr: ErrInvalidManifest},
		{name: "not JSON", content: `{"version": "1.0.0"`, version: "1.2.0", wantErr: ErrInvalidManifest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			content := []byte(tt.content)

			// Act
			got, err := NPMVersionEditor.Edit(content, tt.version)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, string(got))
		})
	}
}

const lockfileV3Content = `{
  "name": "web",
  "version":   "1.0.0",
  "lockfileVersion": 3,
  "packages": {
    "node_modules/dep": { "version": "0.0.1" },
    "": {
      "name": "web",
      "version" : "1.0.0",
      "dependencies": { "dep": "^0.0.1" }
    }
  },
  "dependencies": { "dep": { "version": "0.0.1" } }
}
`

func TestNPMLockfileVersion(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
		wantErr error
	}{
		{
			name: "v3 sets the top-level and the root package versions only", content: lockfileV3Content,
			want: `{
  "name": "web",
  "version":   "1.2.0",
  "lockfileVersion": 3,
  "packages": {
    "node_modules/dep": { "version": "0.0.1" },
    "": {
      "name": "web",
      "version" : "1.2.0",
      "dependencies": { "dep": "^0.0.1" }
    }
  },
  "dependencies": { "dep": { "version": "0.0.1" } }
}
`,
		},
		{
			name: "v1 has only the top-level version", content: `{"name":"web","version":"1.0.0","lockfileVersion":1,"dependencies":{"dep":{"version":"0.0.1"}}}`,
			want: `{"name":"web","version":"1.2.0","lockfileVersion":1,"dependencies":{"dep":{"version":"0.0.1"}}}`,
		},
		{name: "no version to set", content: `{"name":"web","packages":{"":{"name":"web"}}}`, want: `{"name":"web","packages":{"":{"name":"web"}}}`},
		{name: "no root package", content: `{"version":"1.0.0","packages":{}}`, want: `{"version":"1.2.0","packages":{}}`},
		{name: "a root version that is not a string", content: `{"version":1}`, wantErr: ErrInvalidManifest},
		{name: "a root package version that is not a string", content: `{"version":"1.0.0","packages":{"":{"version":null}}}`, wantErr: ErrInvalidManifest},
		{name: "packages that is not an object", content: `{"version":"1.0.0","packages":[]}`, wantErr: ErrInvalidManifest},
		{name: "not an object", content: `[]`, wantErr: ErrInvalidManifest},
		{name: "not JSON", content: `{"version":`, wantErr: ErrInvalidManifest},
		{name: "empty", content: ``, wantErr: ErrInvalidManifest},
	}
	for _, name := range []string{"package-lock.json", "npm-shrinkwrap.json"} {
		editor := npmLockfileEditor(name)
		for _, tt := range tests {
			t.Run(name+" "+tt.name, func(t *testing.T) {
				// Arrange
				content := []byte(tt.content)

				// Act
				got, err := editor.Edit(content, "1.2.0")

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, tt.want, string(got))
				assert.Equal(t, tt.content, string(content), "the input is not modified")
			})
		}
	}
}
