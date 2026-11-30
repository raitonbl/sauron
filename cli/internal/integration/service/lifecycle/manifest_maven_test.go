package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

func TestSetMavenProjectVersion(t *testing.T) {
	tests := []struct {
		name    string
		content string
		version string
		want    string
		wantErr error
	}{
		{
			name: "only the project version", content: pomXML, version: "2.0.0",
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
		{name: "a version inherited from the parent", content: `<project><parent><version>1</version></parent></project>`, version: "2.0.0", wantErr: errNoManifestVersion},
		{name: "an empty version", content: `<project><version></version></project>`, version: "2.0.0", wantErr: errNoManifestVersion},
		{name: "not XML", content: `<project>`, version: "2.0.0", wantErr: errInvalidManifest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			content := []byte(tt.content)

			// Act
			got, err := mavenVersionEditor.Edit(content, tt.version)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, string(got))
		})
	}
}
