package npm

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func firstSourceWinsChain() configChain {
	first := sourceFromNpmrcEntries("first", parseNpmrc("@acme:registry=https://first.example.com/\n//a.example.com/:_authToken=first-a\n"), "")
	second := sourceFromNpmrcEntries("second", parseNpmrc("registry=https://second.example.com/\n@acme:registry=https://second-acme.example.com/\n@other:registry=https://second-other.example.com/\n//a.example.com/:_authToken=second-a\n//b.example.com/:_authToken=second-b\n"), "")
	return configChain{sources: []configSource{first, second}, log: zap.NewNop()}
}

func TestConfigChainRegistryFirstSourceWinsPerField(t *testing.T) {
	tests := []struct {
		name  string
		scope string
		want  string
	}{
		{name: "a scope the first sets", scope: "@acme", want: "https://first.example.com/"},
		{name: "a scope only the second sets", scope: "@other", want: "https://second-other.example.com/"},
		{name: "the default only the second sets", want: "https://second.example.com/"},
		{name: "a scope no source sets takes the default", scope: "@none", want: "https://second.example.com/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := firstSourceWinsChain()

			// Act
			got, err := c.registry(tt.scope)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestConfigChainAuthorizationFirstSourceWinsPerField(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{name: "a host the first sets", url: "https://a.example.com/p", want: "Bearer first-a"},
		{name: "a host only the second sets", url: "https://b.example.com/p", want: "Bearer second-b"},
		{name: "a host none sets", url: "https://c.example.com/p"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := firstSourceWinsChain()

			// Act
			got, err := c.authorization("", tt.url)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestConfigChainLogsTheFileAndNeverTheSecret(t *testing.T) {
	// Arrange
	core, logs := observer.New(zap.DebugLevel)
	c := configChain{
		sources: []configSource{
			sourceFromNpmrcEntries("/home/.npmrc", parseNpmrc("//r.example.com/:_authToken=s3cret\n"), ""),
			sourceFromNpmrcEntries("/home/.yarnrc", parseYarnClassicRc("registry \"https://r.example.com/\"\n"), ""),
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

func TestConfigChainLogsNoCredentialOfARegistry(t *testing.T) {
	// Arrange
	t.Setenv("NPM_TEST_PASS", "hunter2")
	core, logs := observer.New(zap.DebugLevel)
	c := configChain{
		sources: []configSource{sourceFromNpmrcEntries("/home/.npmrc", parseNpmrc("registry=https://alice:${NPM_TEST_PASS}@npm.example.com/path?token=t0k\n"), "")},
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
