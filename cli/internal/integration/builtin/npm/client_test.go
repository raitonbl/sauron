package npm

import (
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

// allFiles are one file per kind, each naming the registry of its own.
var allFiles = map[string]string{
	npmrcName:     "registry=https://npmrc.example.com/\n",
	pnpmrcName:    "registry=https://pnpm.example.com/\n",
	yarnrcYMLName: "npmRegistryServer: \"https://berry.example.com/\"\n",
	yarnrcName:    "registry \"https://classic.example.com/\"\n",
}

func TestClientReadsOnlyItsSources(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		// without removes these files from allFiles, to see which source answers next.
		without []string
		client  string
		want    string
	}{
		{name: "npm reads .npmrc", client: config.ClientNpm, want: "https://npmrc.example.com/"},
		{name: "npm ignores every other file", client: config.ClientNpm, without: []string{npmrcName}, want: "https://registry.npmjs.org/"},
		{name: "pnpm prefers .npmrc", client: config.ClientPnpm, want: "https://npmrc.example.com/"},
		{name: "pnpm then reads its own rc", client: config.ClientPnpm, without: []string{npmrcName}, want: "https://pnpm.example.com/"},
		{name: "pnpm ignores Yarn's files", client: config.ClientPnpm, without: []string{npmrcName, pnpmrcName}, want: "https://registry.npmjs.org/"},
		{name: "yarn prefers .yarnrc.yml", client: config.ClientYarn, want: "https://berry.example.com/"},
		{name: "yarn then reads .yarnrc", client: config.ClientYarn, without: []string{yarnrcYMLName}, want: "https://classic.example.com/"},
		{name: "yarn then reads .npmrc", client: config.ClientYarn, without: []string{yarnrcYMLName, yarnrcName}, want: "https://npmrc.example.com/"},
		{name: "yarn ignores pnpm's rc", client: config.ClientYarn, without: []string{yarnrcYMLName, yarnrcName, npmrcName}, want: "https://registry.npmjs.org/"},
		{name: "auto prefers .npmrc", client: config.ClientAuto, want: "https://npmrc.example.com/"},
		{name: "auto then pnpm's rc", client: config.ClientAuto, without: []string{npmrcName}, want: "https://pnpm.example.com/"},
		{name: "auto then .yarnrc.yml", client: config.ClientAuto, without: []string{npmrcName, pnpmrcName}, want: "https://berry.example.com/"},
		{name: "auto then .yarnrc", client: config.ClientAuto, without: []string{npmrcName, pnpmrcName, yarnrcYMLName}, want: "https://classic.example.com/"},
		{name: "auto with no file", client: config.ClientAuto, without: []string{npmrcName, pnpmrcName, yarnrcYMLName, yarnrcName}, want: "https://registry.npmjs.org/"},
		{name: "no client is auto", client: "", want: "https://npmrc.example.com/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			files := map[string]string{}
			maps.Copy(files, allFiles)
			for _, p := range tt.without {
				delete(files, p)
			}
			paths := hostFiles(t, files)

			// Act
			c, err := readChain(tt.client, paths, zap.NewNop())
			require.NoError(t, err)
			got, err := c.registry("")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestClientEnvironment(t *testing.T) {
	tests := []struct {
		name   string
		client string
		env    map[string]string
		want   string
	}{
		{name: "npm: NPM_CONFIG_REGISTRY beats .npmrc", client: config.ClientNpm, env: map[string]string{"NPM_CONFIG_REGISTRY": "https://env.example.com/"}, want: "https://env.example.com/"},
		{name: "pnpm: NPM_CONFIG_REGISTRY beats both files", client: config.ClientPnpm, env: map[string]string{"NPM_CONFIG_REGISTRY": "https://env.example.com/"}, want: "https://env.example.com/"},
		{name: "yarn: YARN_NPM_REGISTRY_SERVER beats the files", client: config.ClientYarn, env: map[string]string{"YARN_NPM_REGISTRY_SERVER": "https://env.example.com/"}, want: "https://env.example.com/"},
		{name: "yarn: YARN_REGISTRY beats .yarnrc", client: config.ClientYarn, env: map[string]string{"YARN_REGISTRY": "https://env-classic.example.com/"}, want: "https://berry.example.com/"},
		{name: "npm ignores Yarn's variables", client: config.ClientNpm, env: map[string]string{"YARN_NPM_REGISTRY_SERVER": "https://env.example.com/"}, want: "https://npmrc.example.com/"},
		{name: "yarn ignores npm's variable before its own files", client: config.ClientYarn, env: map[string]string{"NPM_CONFIG_REGISTRY": "https://env.example.com/"}, want: "https://berry.example.com/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			paths := hostFiles(t, allFiles)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			// Act
			c, err := readChain(tt.client, paths, zap.NewNop())
			require.NoError(t, err)
			got, err := c.registry("")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestClientEnvironmentWithNoFile(t *testing.T) {
	// Arrange
	paths := hostFiles(t, nil)
	t.Setenv("YARN_NPM_AUTH_TOKEN", "tok")
	t.Setenv("YARN_NPM_REGISTRY_SERVER", "https://env.example.com/")

	// Act
	c, err := readChain(config.ClientYarn, paths, zap.NewNop())
	require.NoError(t, err)
	registry, err := c.registry("")
	require.NoError(t, err)
	auth, err := c.authorization("", "https://env.example.com/pkg")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "https://env.example.com/", registry)
	assert.Equal(t, "Bearer tok", auth)
}

func TestAutoTakesEachCredentialFromTheFirstSourceThatSetsIt(t *testing.T) {
	// Arrange
	paths := hostFiles(t, map[string]string{
		npmrcName:     "//a.example.com/:_authToken=npmrc-a\n",
		pnpmrcName:    "//a.example.com/:_authToken=pnpm-a\n//b.example.com/:_authToken=pnpm-b\n",
		yarnrcYMLName: "npmRegistries:\n  \"//c.example.com\":\n    npmAuthToken: berry-c\n  \"//b.example.com\":\n    npmAuthToken: berry-b\n",
	})
	c, err := readChain(config.ClientAuto, paths, zap.NewNop())
	require.NoError(t, err)
	tests := []struct{ host, want string }{
		{host: "a.example.com", want: "Bearer npmrc-a"},
		{host: "b.example.com", want: "Bearer pnpm-b"},
		{host: "c.example.com", want: "Bearer berry-c"},
		{host: "d.example.com"},
	}
	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			// Act
			got, err := c.authorization("", "https://"+tt.host+"/pkg")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestExplicitClientDoesNotReadOtherCredentials(t *testing.T) {
	// Arrange
	paths := hostFiles(t, map[string]string{
		yarnrcYMLName: "npmRegistries:\n  \"//a.example.com\":\n    npmAuthToken: berry\n",
	})
	c, err := readChain(config.ClientNpm, paths, zap.NewNop())
	require.NoError(t, err)

	// Act
	got, err := c.authorization("", "https://a.example.com/pkg")

	// Assert
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestReadChainRefusesAYarnrcYMLThatIsNotYAML(t *testing.T) {
	// Arrange
	paths := hostFiles(t, map[string]string{yarnrcYMLName: "npmScopes: [a"})

	// Act
	_, err := readChain(config.ClientAuto, paths, zap.NewNop())

	// Assert
	require.ErrorContains(t, err, yarnrcYMLName)
}

func TestReadChainSkipsAFileAClientDoesNotRead(t *testing.T) {
	// Arrange
	paths := hostFiles(t, map[string]string{yarnrcYMLName: "npmScopes: [a"})

	// Act
	_, err := readChain(config.ClientNpm, paths, zap.NewNop())

	// Assert
	require.NoError(t, err)
}
