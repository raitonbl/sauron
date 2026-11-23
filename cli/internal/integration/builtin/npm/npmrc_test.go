package npm

import (
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newNpmrc(t *testing.T, content string) npmrc {
	t.Helper()
	fs := afero.NewMemMapFs()
	t.Setenv("NPM_CONFIG_USERCONFIG", "/home/.npmrc")
	require.NoError(t, afero.WriteFile(fs, "/home/.npmrc", []byte(content), 0o600))
	rc, err := readNpmrc(fs)
	require.NoError(t, err)
	return rc
}

func TestNpmrcRegistry(t *testing.T) {
	const file = "registry=https://file.example.com/\n@acme:registry=https://acme.example.com/npm\n"
	tests := []struct {
		name    string
		content string
		env     string
		scope   string
		want    string
		wantErr bool
	}{
		{name: "the scope wins", content: file, scope: "@acme", want: "https://acme.example.com/npm"},
		{name: "another scope falls to the default", content: file, scope: "@other", want: "https://file.example.com/"},
		{name: "an unscoped package", content: file, want: "https://file.example.com/"},
		{name: "the environment beats the file", content: file, env: "https://env.example.com/", want: "https://env.example.com/"},
		{name: "the scope beats the environment", content: file, env: "https://env.example.com/", scope: "@acme", want: "https://acme.example.com/npm"},
		{name: "no file value is npmjs", content: "; nothing\n", want: "https://registry.npmjs.org/"},
		{name: "quotes and comments", content: "# c\nregistry = \"https://q.example.com/\"\n", want: "https://q.example.com/"},
		{name: "an unset variable", content: "registry=${NPM_TEST_UNSET_REGISTRY}\n", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rc := newNpmrc(t, tt.content)
			t.Setenv("NPM_CONFIG_REGISTRY", tt.env)

			// Act
			got, err := rc.registry(tt.scope)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNpmrcAuthorization(t *testing.T) {
	tests := []struct {
		name    string
		content string
		url     string
		want    string
		wantErr bool
	}{
		{name: "a token", content: "//r.example.com/:_authToken=tok\n", url: "https://r.example.com/pkg", want: "Bearer tok"},
		{name: "a token with a variable", content: "//r.example.com/:_authToken=${NPM_TEST_TOKEN}\n", url: "https://r.example.com/pkg", want: "Bearer s3cret"},
		{name: "an _auth", content: "//r.example.com/:_auth=dTpw\n", url: "https://r.example.com/pkg", want: "Basic dTpw"},
		{name: "a username and a base64 password", content: "//r.example.com/:username=u\n//r.example.com/:_password=cHc=\n", url: "https://r.example.com/pkg", want: "Basic dTpwdw=="},
		{name: "the longest path wins", content: "//r.example.com/:_authToken=host\n//r.example.com/npm/:_authToken=path\n", url: "https://r.example.com/npm/pkg", want: "Bearer path"},
		{name: "a parent path", content: "//r.example.com/npm/:_authToken=path\n", url: "https://r.example.com/npm/a/b.tgz", want: "Bearer path"},
		{name: "a port", content: "//r.example.com:8443/:_authToken=tok\n", url: "https://r.example.com:8443/pkg", want: "Bearer tok"},
		{name: "another host", content: "//other.example.com/:_authToken=tok\n", url: "https://r.example.com/pkg"},
		{name: "a username without a password", content: "//r.example.com/:username=u\n", url: "https://r.example.com/pkg", wantErr: true},
		{name: "an unset variable", content: "//r.example.com/:_authToken=${NPM_TEST_UNSET}\n", url: "https://r.example.com/pkg", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("NPM_TEST_TOKEN", "s3cret")
			rc := newNpmrc(t, tt.content)

			// Act
			got, err := rc.authorization(tt.url)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReadNpmrcMissing(t *testing.T) {
	// Arrange
	t.Setenv("NPM_CONFIG_USERCONFIG", "/nowhere/.npmrc")

	// Act
	rc, err := readNpmrc(afero.NewMemMapFs())

	// Assert
	require.NoError(t, err)
	got, err := rc.registry("")
	require.NoError(t, err)
	assert.Equal(t, "https://registry.npmjs.org/", got)
}
