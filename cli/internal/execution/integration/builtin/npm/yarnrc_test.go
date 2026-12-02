package npm

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func yarnChain(t *testing.T, content, registryEnv, tokenEnv string) configChain {
	t.Helper()
	s, err := parseYarnrcYML("/home/.yarnrc.yml", []byte(content), registryEnv, tokenEnv)
	require.NoError(t, err)
	return configChain{sources: []configSource{s}, log: zap.NewNop()}
}

func TestYarnrcYMLRegistry(t *testing.T) {
	const file = `
npmRegistryServer: "https://file.example.com/"
npmScopes:
  acme:
    npmRegistryServer: "https://acme.example.com/npm"
`
	tests := []struct {
		name    string
		content string
		env     string
		scope   string
		want    string
	}{
		{name: "the scope wins", content: file, scope: "@acme", want: "https://acme.example.com/npm"},
		{name: "another scope falls to the default", content: file, scope: "@other", want: "https://file.example.com/"},
		{name: "an unscoped package", content: file, want: "https://file.example.com/"},
		{name: "the environment beats the file", content: file, env: "https://env.example.com/", want: "https://env.example.com/"},
		{name: "the scope beats the environment", content: file, env: "https://env.example.com/", scope: "@acme", want: "https://acme.example.com/npm"},
		{name: "a scope with no registry of its own", content: "npmScopes:\n  acme:\n    npmAuthToken: tok\n", scope: "@acme", want: "https://registry.npmjs.org/"},
		{name: "nothing set", content: "enableTelemetry: false\n", want: "https://registry.npmjs.org/"},
		{name: "a variable", content: `npmRegistryServer: "${YARN_TEST_HOST}"`, want: "https://var.example.com/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("YARN_TEST_HOST", "https://var.example.com/")
			c := yarnChain(t, tt.content, tt.env, "")

			// Act
			got, err := c.registry(tt.scope)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestYarnrcYMLAuthorization(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		tokenEnv string
		scope    string
		url      string
		want     string
		wantMsg  string
	}{
		{name: "a token for a host", content: "npmRegistries:\n  \"//r.example.com\":\n    npmAuthToken: tok\n", url: "https://r.example.com/pkg", want: "Bearer tok"},
		{name: "a token for a registry written as a URL", content: "npmRegistries:\n  \"https://r.example.com/\":\n    npmAuthToken: tok\n", url: "https://r.example.com/pkg", want: "Bearer tok"},
		{name: "a token for a path", content: "npmRegistries:\n  \"//r.example.com/npm\":\n    npmAuthToken: tok\n", url: "https://r.example.com/npm/a/b.tgz", want: "Bearer tok"},
		{name: "the longest path wins", content: "npmRegistries:\n  \"//r.example.com\":\n    npmAuthToken: host\n  \"//r.example.com/npm\":\n    npmAuthToken: path\n", url: "https://r.example.com/npm/pkg", want: "Bearer path"},
		{name: "a token with a variable", content: "npmRegistries:\n  \"//r.example.com\":\n    npmAuthToken: \"${YARN_TEST_TOKEN}\"\n", url: "https://r.example.com/pkg", want: "Bearer s3cret"},
		{name: "an ident written plainly", content: "npmRegistries:\n  \"//r.example.com\":\n    npmAuthIdent: \"u:pw\"\n", url: "https://r.example.com/pkg", want: "Basic dTpwdw=="},
		{name: "an ident that is base64", content: "npmRegistries:\n  \"//r.example.com\":\n    npmAuthIdent: \"dTpwdw==\"\n", url: "https://r.example.com/pkg", want: "Basic dTpwdw=="},
		{name: "the token beats the ident", content: "npmRegistries:\n  \"//r.example.com\":\n    npmAuthIdent: \"u:pw\"\n    npmAuthToken: tok\n", url: "https://r.example.com/pkg", want: "Bearer tok"},
		{
			name:    "a scope's token is the token of its registry",
			content: "npmScopes:\n  acme:\n    npmRegistryServer: \"https://acme.example.com/npm\"\n    npmAuthToken: scoped\n",
			scope:   "@acme", url: "https://acme.example.com/npm/@acme%2Ftool", want: "Bearer scoped",
		},
		{
			name:    "a scope with no registry reads under the default one",
			content: "npmRegistryServer: \"https://file.example.com\"\nnpmScopes:\n  acme:\n    npmAuthIdent: \"u:pw\"\n",
			scope:   "@acme", url: "https://file.example.com/pkg", want: "Basic dTpwdw==",
		},
		{
			name:    "a scope's token is for its packages only",
			content: "npmRegistryServer: \"https://npm.example.com/\"\nnpmAuthToken: corp\nnpmScopes:\n  oss:\n    npmAuthToken: oss\n",
			url:     "https://npm.example.com/tool", want: "Bearer corp",
		},
		{
			name:    "a scope's token over the registry's",
			content: "npmRegistryServer: \"https://npm.example.com/\"\nnpmAuthToken: corp\nnpmScopes:\n  oss:\n    npmAuthToken: oss\n",
			scope:   "@oss", url: "https://npm.example.com/@oss%2Ftool", want: "Bearer oss",
		},
		{
			name:    "a scope with no token takes the registry's",
			content: "npmRegistryServer: \"https://npm.example.com/\"\nnpmAuthToken: corp\nnpmScopes:\n  oss:\n    npmAuthToken: oss\n",
			scope:   "@other", url: "https://npm.example.com/@other%2Ftool", want: "Bearer corp",
		},
		{
			name:    "the default token reaches the registry of a scope that has no token",
			content: "npmAuthToken: top\nnpmScopes:\n  corp:\n    npmRegistryServer: \"https://npm.example.com/\"\n",
			scope:   "@corp", url: "https://npm.example.com/@corp%2Ftool", want: "Bearer top",
		},
		{
			name:    "the default token does not reach a host that is no registry of the file",
			content: "npmAuthToken: top\nnpmScopes:\n  corp:\n    npmRegistryServer: \"https://npm.example.com/\"\n",
			scope:   "@corp", url: "https://cdn.example.com/tool.tgz",
		},
		{
			name:    "a registry's own token over the default one",
			content: "npmAuthToken: top\nnpmScopes:\n  corp:\n    npmRegistryServer: \"https://npm.example.com/\"\nnpmRegistries:\n  \"//npm.example.com\":\n    npmAuthToken: own\n",
			scope:   "@corp", url: "https://npm.example.com/@corp%2Ftool", want: "Bearer own",
		},
		{
			name:    "a scope's token for a registry that is not its own",
			content: "npmScopes:\n  corp:\n    npmRegistryServer: \"https://npm.example.com/\"\n    npmAuthToken: corp\n",
			scope:   "@corp", url: "https://cdn.example.com/tool.tgz",
		},
		{name: "the default token", content: "npmRegistryServer: \"https://file.example.com\"\nnpmAuthToken: top\n", url: "https://file.example.com/pkg", want: "Bearer top"},
		{name: "the default token of the public registry", content: "npmAuthToken: top\n", url: "https://registry.npmjs.org/pkg", want: "Bearer top"},
		{name: "the environment's token beats the file's", content: "npmAuthToken: top\n", tokenEnv: "env", url: "https://registry.npmjs.org/pkg", want: "Bearer env"},
		{name: "another host", content: "npmRegistries:\n  \"//other.example.com\":\n    npmAuthToken: tok\n", url: "https://r.example.com/pkg"},
		{name: "an unset variable", content: "npmRegistries:\n  \"//r.example.com\":\n    npmAuthToken: \"${YARN_TEST_UNSET}\"\n", url: "https://r.example.com/pkg", wantMsg: "/home/.yarnrc.yml: ${YARN_TEST_UNSET} is not set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("YARN_TEST_TOKEN", "s3cret")
			c := yarnChain(t, tt.content, "", tt.tokenEnv)

			// Act
			got, err := c.authorization(tt.scope, tt.url)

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

func TestYarnrcYMLCredentialsDoNotDependOnMapOrder(t *testing.T) {
	// Arrange
	const file = "npmRegistries:\n  \"https://r.example.com/\":\n    npmAuthToken: url\n  \"//r.example.com\":\n    npmAuthToken: slashes\n"

	// Act
	got := map[string]int{}
	for range 50 {
		auth, err := yarnChain(t, file, "", "").authorization("", "https://r.example.com/pkg")
		require.NoError(t, err)
		got[auth]++
	}

	// Assert
	assert.Equal(t, map[string]int{"Bearer slashes": 50}, got)
}

func TestParseYarnrcYMLRefusesWhatIsNotYAML(t *testing.T) {
	// Act
	_, err := parseYarnrcYML("/home/.yarnrc.yml", []byte("npmScopes: [a"), "", "")

	// Assert
	require.ErrorContains(t, err, "/home/.yarnrc.yml")
}

func TestParseYarnrcYMLReadsNoVariableUntilItIsUsed(t *testing.T) {
	// Arrange
	const file = "npmAuthToken: top\nnpmScopes:\n  corp:\n    npmRegistryServer: \"${YARN_TEST_UNSET}\"\n    npmAuthToken: tok\n"

	// Act
	c := yarnChain(t, file, "", "")
	_, errRegistry := c.registry("@corp")
	got, errAuth := c.authorization("", "https://registry.npmjs.org/pkg")

	// Assert
	require.ErrorContains(t, errRegistry, "YARN_TEST_UNSET")
	require.NoError(t, errAuth, "a credential for a registry that cannot be named is for no other")
	assert.Equal(t, "Bearer top", got)
}

func TestYarnrcClassic(t *testing.T) {
	const file = "# a comment\nregistry \"https://file.example.com/\"\n\"@acme:registry\" \"https://acme.example.com/npm\"\n--install.frozen true\n"
	tests := []struct {
		name  string
		env   string
		scope string
		want  string
	}{
		{name: "the default", want: "https://file.example.com/"},
		{name: "a scope", scope: "@acme", want: "https://acme.example.com/npm"},
		{name: "the environment beats the file", env: "https://env.example.com/", want: "https://env.example.com/"},
		{name: "the scope beats the environment", env: "https://env.example.com/", scope: "@acme", want: "https://acme.example.com/npm"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := configChain{sources: []configSource{sourceFromNpmrcEntries("/home/.yarnrc", parseYarnClassicRc(file), tt.env)}, log: zap.NewNop()}

			// Act
			got, err := c.registry(tt.scope)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseYarnClassicRc(t *testing.T) {
	tests := []struct {
		name string
		data string
		want map[string]string
	}{
		{name: "quoted and bare", data: "registry \"https://a/\"\nlast-update-check 123\n", want: map[string]string{"registry": "https://a/", "last-update-check": "123"}},
		{name: "tabs", data: "registry\thttps://a/\n", want: map[string]string{"registry": "https://a/"}},
		{name: "comments and blanks", data: "\n# c\nregistry https://a/\n", want: map[string]string{"registry": "https://a/"}},
		{name: "a key with no value", data: "registry\n", want: map[string]string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := parseYarnClassicRc(tt.data)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
