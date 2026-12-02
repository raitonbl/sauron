package npm

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

const testRegistry = "https://npm.test"

var (
	errBoom   = errors.New("boom")
	errServer = errors.New("500 Internal Server Error")
)

var acceptHeaders = []service.Header{{Name: "Accept", Value: "application/vnd.npm.install-v1+json"}}

const (
	npmrcName     = ".npmrc"
	pnpmrcName    = "pnpm/rc"
	yarnrcName    = ".yarnrc"
	yarnrcYMLName = ".yarnrc.yml"
)

// Returns the paths of the four host files under a new temporary directory, written or not, and
// clears the variables that name a registry, so the host's own never apply.
func hostFiles(t *testing.T, files map[string]string) hostPaths {
	t.Helper()
	for _, name := range []string{"NPM_CONFIG_REGISTRY", "YARN_NPM_REGISTRY_SERVER", "YARN_NPM_AUTH_TOKEN", "YARN_REGISTRY"} {
		t.Setenv(name, "")
	}
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	at := func(name string) string { return filepath.Join(dir, filepath.FromSlash(name)) }
	return hostPaths{npmrc: at(npmrcName), pnpmrc: at(pnpmrcName), yarnrc: at(yarnrcName), yarnrcYML: at(yarnrcYMLName)}
}
