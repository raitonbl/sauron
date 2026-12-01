package npm

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// registryEnv stands for $NPM_CONFIG_REGISTRY.
func npmrcChain(content, registryEnv string) configChain {
	return configChain{sources: []configSource{sourceFromNpmrcEntries("/home/.npmrc", parseNpmrc(content), registryEnv)}, log: zap.NewNop()}
}

func TestNpmrcRegistry(t *testing.T) {
	const file = "registry=https://file.example.com/\n@acme:registry=https://acme.example.com/npm\n"
	tests := []struct {
		name    string
		content string
		env     string
		scope   string
		want    string
		wantMsg string
	}{
		{name: "the scope wins", content: file, scope: "@acme", want: "https://acme.example.com/npm"},
		{name: "another scope falls to the default", content: file, scope: "@other", want: "https://file.example.com/"},
		{name: "an unscoped package", content: file, want: "https://file.example.com/"},
		{name: "the environment beats the file", content: file, env: "https://env.example.com/", want: "https://env.example.com/"},
		{name: "the scope beats the environment", content: file, env: "https://env.example.com/", scope: "@acme", want: "https://acme.example.com/npm"},
		{name: "no file value is npmjs", content: "; nothing\n", want: "https://registry.npmjs.org/"},
		{name: "quotes and comments", content: "# c\nregistry = \"https://q.example.com/\"\n", want: "https://q.example.com/"},
		{name: "a variable in a value", content: "registry=${NPM_TEST_HOST}\n", want: "https://var.example.com/"},
		{name: "an unset variable", content: "registry=${NPM_TEST_UNSET_REGISTRY}\n", wantMsg: "/home/.npmrc: ${NPM_TEST_UNSET_REGISTRY} is not set"},
		{name: "every unset variable is listed", content: "registry=${NPM_TEST_UNSET_REGISTRY}/${NPM_TEST_UNSET_PATH}\n", wantMsg: "/home/.npmrc: ${NPM_TEST_UNSET_REGISTRY} is not set\n${NPM_TEST_UNSET_PATH} is not set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("NPM_TEST_HOST", "https://var.example.com/")
			c := npmrcChain(tt.content, tt.env)

			// Act
			got, err := c.registry(tt.scope)

			// Assert
			if tt.wantMsg != "" {
				require.EqualError(t, err, tt.wantMsg)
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
		wantMsg string
	}{
		{name: "a token", content: "//r.example.com/:_authToken=tok\n", url: "https://r.example.com/pkg", want: "Bearer tok"},
		{name: "a token with a variable", content: "//r.example.com/:_authToken=${NPM_TEST_TOKEN}\n", url: "https://r.example.com/pkg", want: "Bearer s3cret"},
		{name: "an _auth", content: "//r.example.com/:_auth=dTpw\n", url: "https://r.example.com/pkg", want: "Basic dTpw"},
		{name: "a username and a base64 password", content: "//r.example.com/:username=u\n//r.example.com/:_password=cHc=\n", url: "https://r.example.com/pkg", want: "Basic dTpwdw=="},
		{name: "the token beats the _auth", content: "//r.example.com/:_auth=dTpw\n//r.example.com/:_authToken=tok\n", url: "https://r.example.com/pkg", want: "Bearer tok"},
		{name: "the longest path wins", content: "//r.example.com/:_authToken=host\n//r.example.com/npm/:_authToken=path\n", url: "https://r.example.com/npm/pkg", want: "Bearer path"},
		{name: "a parent path", content: "//r.example.com/npm/:_authToken=path\n", url: "https://r.example.com/npm/a/b.tgz", want: "Bearer path"},
		{name: "a port", content: "//r.example.com:8443/:_authToken=tok\n", url: "https://r.example.com:8443/pkg", want: "Bearer tok"},
		{name: "another host", content: "//other.example.com/:_authToken=tok\n", url: "https://r.example.com/pkg"},
		{name: "a username without a password", content: "//r.example.com/:username=u\n", url: "https://r.example.com/pkg", wantMsg: "/home/.npmrc: //r.example.com/:username has no //r.example.com/:_password"},
		{name: "a password that is not base64", content: "//r.example.com/:username=u\n//r.example.com/:_password=!\n", url: "https://r.example.com/pkg", wantMsg: "/home/.npmrc: //r.example.com/:_password is not base64"},
		{name: "an unset variable", content: "//r.example.com/:_authToken=${NPM_TEST_UNSET}\n", url: "https://r.example.com/pkg", wantMsg: "/home/.npmrc: ${NPM_TEST_UNSET} is not set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("NPM_TEST_TOKEN", "s3cret")
			c := npmrcChain(tt.content, "")

			// Act
			got, err := c.authorization("", tt.url)

			// Assert
			if tt.wantMsg != "" {
				require.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
