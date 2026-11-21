package manifest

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

const pomXML = `<?xml version="1.0"?>
<project>
  <parent>
    <version>9.9.9</version>
  </parent>
  <artifactId>core</artifactId>
  <version>1.0.0</version>
  <dependencies>
    <dependency><version>3.0</version></dependency>
  </dependencies>
</project>
`

const goMod = `module example.com/api

// the language version
go 1.22

require example.com/lib v1.0.0
`

func TestEditor(t *testing.T) {
	tests := []struct {
		name    string
		editor  Editor
		content string
		version string
		want    string
		wantErr error
	}{
		{
			name: "npm: only the top-level version", editor: NpmVersion, content: packageJSON, version: "1.2.0",
			want: `{
  "name": "web",
  "scripts": { "version": "echo nested" },
  "config": [{ "version": "0.0.1" }],
  "version":   "1.2.0",
  "private": true
}
`,
		},
		{name: "npm: no version", editor: NpmVersion, content: `{"name": "web"}`, version: "1.2.0", wantErr: ErrNoVersion},
		{name: "npm: a version that is not a string", editor: NpmVersion, content: `{"version": 1}`, version: "1.2.0", wantErr: ErrInvalid},
		{name: "npm: not an object", editor: NpmVersion, content: `[]`, version: "1.2.0", wantErr: ErrInvalid},
		{
			name: "maven: only the project version", editor: MavenVersion, content: pomXML, version: "2.0.0",
			want: `<?xml version="1.0"?>
<project>
  <parent>
    <version>9.9.9</version>
  </parent>
  <artifactId>core</artifactId>
  <version>2.0.0</version>
  <dependencies>
    <dependency><version>3.0</version></dependency>
  </dependencies>
</project>
`,
		},
		{name: "maven: a version inherited from the parent", editor: MavenVersion, content: `<project><parent><version>1</version></parent></project>`, version: "2.0.0", wantErr: ErrNoVersion},
		{name: "maven: an empty version", editor: MavenVersion, content: `<project><version></version></project>`, version: "2.0.0", wantErr: ErrNoVersion},
		{name: "maven: not XML", editor: MavenVersion, content: `<project>`, version: "2.0.0", wantErr: ErrInvalid},
		{
			name: "go: the go directive, comments kept", editor: GoVersion, content: goMod, version: "1.24",
			want: "module example.com/api\n\n// the language version\ngo 1.24\n\nrequire example.com/lib v1.0.0\n",
		},
		{name: "go: an invalid version", editor: GoVersion, content: goMod, version: "one", wantErr: ErrInvalid},
		{name: "go: not a go.mod", editor: GoVersion, content: "module", version: "1.24", wantErr: ErrInvalid},
		{
			name: "toolchain: added when absent", editor: GoToolchain, content: goMod, version: "go1.24.2",
			want: "module example.com/api\n\n// the language version\ngo 1.22\n\ntoolchain go1.24.2\n\nrequire example.com/lib v1.0.0\n",
		},
		{name: "toolchain: an invalid name", editor: GoToolchain, content: goMod, version: "1.24.2", wantErr: ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			content := []byte(tt.content)

			// Act
			got, err := tt.editor.Edit(content, tt.version)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, string(got))
		})
	}
}
