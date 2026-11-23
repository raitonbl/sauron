package npm

import (
	"fmt"
	"maps"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

func TestChainFirstSourceWinsPerField(t *testing.T) {
	// Arrange
	first := entriesSource("first", parseNpmrc("@acme:registry=https://first.example.com/\n//a.example.com/:_authToken=first-a\n"), "")
	second := entriesSource("second", parseNpmrc("registry=https://second.example.com/\n@acme:registry=https://second-acme.example.com/\n@other:registry=https://second-other.example.com/\n//a.example.com/:_authToken=second-a\n//b.example.com/:_authToken=second-b\n"), "")
	c := chain{sources: []source{first, second}, log: zap.NewNop()}
	tests := []struct {
		name  string
		scope string
		url   string
		want  string
	}{
		{name: "a scope the first sets", scope: "@acme", want: "https://first.example.com/"},
		{name: "a scope only the second sets", scope: "@other", want: "https://second-other.example.com/"},
		{name: "the default only the second sets", want: "https://second.example.com/"},
		{name: "a scope no source sets takes the default", scope: "@none", want: "https://second.example.com/"},
		{name: "a host the first sets", url: "https://a.example.com/p", want: "Bearer first-a"},
		{name: "a host only the second sets", url: "https://b.example.com/p", want: "Bearer second-b"},
		{name: "a host none sets", url: "https://c.example.com/p"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			var got string
			var err error
			if tt.url != "" {
				got, err = c.authorization(tt.scope, tt.url)
			} else {
				got, err = c.registry(tt.scope)
			}

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestChainLogsTheFileAndNeverTheSecret(t *testing.T) {
	// Arrange
	core, logs := observer.New(zap.DebugLevel)
	c := chain{
		sources: []source{
			entriesSource("/home/.npmrc", parseNpmrc("//r.example.com/:_authToken=s3cret\n"), ""),
			entriesSource("/home/.yarnrc", parseYarnrc("registry \"https://r.example.com/\"\n"), ""),
		},
		log: zap.New(core),
	}

	// Act
	_, errRegistry := c.registry("")
	_, errAuth := c.authorization("", "https://r.example.com/pkg")

	// Assert
	require.NoError(t, errRegistry)
	require.NoError(t, errAuth)
	entries := logs.All()
	require.Len(t, entries, 2)
	assert.Equal(t, "/home/.yarnrc", entries[0].ContextMap()["file"])
	assert.Equal(t, "/home/.npmrc", entries[1].ContextMap()["file"])
	for _, e := range entries {
		assert.NotContains(t, fmt.Sprint(e.Message, e.ContextMap()), "s3cret")
	}
}

func TestChainLogsNoCredentialOfARegistry(t *testing.T) {
	// Arrange
	t.Setenv("NPM_TEST_PASS", "hunter2")
	core, logs := observer.New(zap.DebugLevel)
	c := chain{
		sources: []source{entriesSource("/home/.npmrc", parseNpmrc("registry=https://alice:${NPM_TEST_PASS}@npm.example.com/path?token=t0k\n"), "")},
		log:     zap.New(core),
	}

	// Act
	got, err := c.registry("")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "https://alice:hunter2@npm.example.com/path?token=t0k", got, "the registry itself keeps its credentials")
	require.Len(t, logs.All(), 1)
	logged := fmt.Sprint(logs.All()[0].ContextMap())
	for _, secret := range []string{"alice", "hunter2", "t0k"} {
		assert.NotContains(t, logged, secret)
	}
	assert.Contains(t, logged, "npm.example.com/path")
}

func TestPnpmRCPath(t *testing.T) {
	tests := []struct {
		name string
		goos string
		xdg  string
		want string
	}{
		{name: "the XDG directory", goos: "linux", xdg: "/xdg", want: "/xdg/pnpm/rc"},
		{name: "the XDG directory wins on macOS", goos: "darwin", xdg: "/xdg", want: "/xdg/pnpm/rc"},
		{name: "linux without XDG", goos: "linux", want: "/home/.config/pnpm/rc"},
		{name: "macOS without XDG", goos: "darwin", want: "/home/Library/Preferences/pnpm/rc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := pnpmRCPath(tt.goos, tt.xdg, "/home")

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

// hostFiles writes one file per kind, each naming the registry of its own, and gives the
// host a $HOME and an $XDG_CONFIG_HOME in the filesystem.
func hostFiles(t *testing.T, files map[string]string) afero.Fs {
	t.Helper()
	t.Setenv("HOME", "/home")
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	for _, name := range []string{"NPM_CONFIG_USERCONFIG", "NPM_CONFIG_REGISTRY", "YARN_NPM_REGISTRY_SERVER", "YARN_NPM_AUTH_TOKEN", "YARN_REGISTRY"} {
		t.Setenv(name, "")
	}
	fs := afero.NewMemMapFs()
	for path, content := range files {
		require.NoError(t, afero.WriteFile(fs, path, []byte(content), 0o600))
	}
	return fs
}

var allFiles = map[string]string{
	"/home/.npmrc":      "registry=https://npmrc.example.com/\n",
	"/xdg/pnpm/rc":      "registry=https://pnpm.example.com/\n",
	"/home/.yarnrc.yml": "npmRegistryServer: \"https://berry.example.com/\"\n",
	"/home/.yarnrc":     "registry \"https://classic.example.com/\"\n",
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
		{name: "npm ignores every other file", client: config.ClientNpm, without: []string{"/home/.npmrc"}, want: "https://registry.npmjs.org/"},
		{name: "pnpm prefers .npmrc", client: config.ClientPnpm, want: "https://npmrc.example.com/"},
		{name: "pnpm then reads its own rc", client: config.ClientPnpm, without: []string{"/home/.npmrc"}, want: "https://pnpm.example.com/"},
		{name: "pnpm ignores Yarn's files", client: config.ClientPnpm, without: []string{"/home/.npmrc", "/xdg/pnpm/rc"}, want: "https://registry.npmjs.org/"},
		{name: "yarn prefers .yarnrc.yml", client: config.ClientYarn, want: "https://berry.example.com/"},
		{name: "yarn then reads .yarnrc", client: config.ClientYarn, without: []string{"/home/.yarnrc.yml"}, want: "https://classic.example.com/"},
		{name: "yarn then reads .npmrc", client: config.ClientYarn, without: []string{"/home/.yarnrc.yml", "/home/.yarnrc"}, want: "https://npmrc.example.com/"},
		{name: "yarn ignores pnpm's rc", client: config.ClientYarn, without: []string{"/home/.yarnrc.yml", "/home/.yarnrc", "/home/.npmrc"}, want: "https://registry.npmjs.org/"},
		{name: "auto prefers .npmrc", client: config.ClientAuto, want: "https://npmrc.example.com/"},
		{name: "auto then pnpm's rc", client: config.ClientAuto, without: []string{"/home/.npmrc"}, want: "https://pnpm.example.com/"},
		{name: "auto then .yarnrc.yml", client: config.ClientAuto, without: []string{"/home/.npmrc", "/xdg/pnpm/rc"}, want: "https://berry.example.com/"},
		{name: "auto then .yarnrc", client: config.ClientAuto, without: []string{"/home/.npmrc", "/xdg/pnpm/rc", "/home/.yarnrc.yml"}, want: "https://classic.example.com/"},
		{name: "auto with no file", client: config.ClientAuto, without: []string{"/home/.npmrc", "/xdg/pnpm/rc", "/home/.yarnrc.yml", "/home/.yarnrc"}, want: "https://registry.npmjs.org/"},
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
			fs := hostFiles(t, files)

			// Act
			c, err := readChain(tt.client, fs, zap.NewNop())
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
			fs := hostFiles(t, allFiles)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			// Act
			c, err := readChain(tt.client, fs, zap.NewNop())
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
	fs := hostFiles(t, nil)
	t.Setenv("YARN_NPM_AUTH_TOKEN", "tok")
	t.Setenv("YARN_NPM_REGISTRY_SERVER", "https://env.example.com/")

	// Act
	c, err := readChain(config.ClientYarn, fs, zap.NewNop())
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
	fs := hostFiles(t, map[string]string{
		"/home/.npmrc":      "//a.example.com/:_authToken=npmrc-a\n",
		"/xdg/pnpm/rc":      "//a.example.com/:_authToken=pnpm-a\n//b.example.com/:_authToken=pnpm-b\n",
		"/home/.yarnrc.yml": "npmRegistries:\n  \"//c.example.com\":\n    npmAuthToken: berry-c\n  \"//b.example.com\":\n    npmAuthToken: berry-b\n",
	})
	c, err := readChain(config.ClientAuto, fs, zap.NewNop())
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
	fs := hostFiles(t, map[string]string{
		"/home/.yarnrc.yml": "npmRegistries:\n  \"//a.example.com\":\n    npmAuthToken: berry\n",
	})
	c, err := readChain(config.ClientNpm, fs, zap.NewNop())
	require.NoError(t, err)

	// Act
	got, err := c.authorization("", "https://a.example.com/pkg")

	// Assert
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestReadChainFailures(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{name: "a .yarnrc.yml that is not YAML", files: map[string]string{"/home/.yarnrc.yml": "npmScopes: [a"}, want: "/home/.yarnrc.yml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fs := hostFiles(t, tt.files)

			// Act
			_, err := readChain(config.ClientAuto, fs, zap.NewNop())

			// Assert
			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestReadChainSkipsAFileAClientDoesNotRead(t *testing.T) {
	// Arrange
	fs := hostFiles(t, map[string]string{"/home/.yarnrc.yml": "npmScopes: [a"})

	// Act
	_, err := readChain(config.ClientNpm, fs, zap.NewNop())

	// Assert
	require.NoError(t, err)
}

func TestNpmUserconfigOverridesTheHomeFile(t *testing.T) {
	// Arrange
	fs := hostFiles(t, map[string]string{
		"/home/.npmrc": "registry=https://home.example.com/\n",
		"/etc/custom":  "registry=https://custom.example.com/\n",
	})
	t.Setenv("NPM_CONFIG_USERCONFIG", "/etc/custom")

	// Act
	c, err := readChain(config.ClientNpm, fs, zap.NewNop())
	require.NoError(t, err)
	got, err := c.registry("")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "https://custom.example.com/", got)
}
