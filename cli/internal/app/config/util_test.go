package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Paths are slash-separated; the new temporary directory is returned.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	return dir
}

// The smallest configuration that validates: what the defaults would have set.
func validConfiguration() Configuration {
	retry := Retry{MaxAttempts: 1}
	return Configuration{
		HTTP:       HTTP{Download: Download{Retry: Retry{MaxAttempts: 1}}},
		Execution:  Execution{Logs: JobLogs{MaxSize: 1}, Poll: Poll{Initial: time.Second, Max: time.Second}},
		Archive:    Archive{MaxSavedEntrySize: 1},
		Web:        Web{Port: 7878, ExecutionCache: ExecutionCache{NumberOfRecords: 10, MaximumDuration: 72 * time.Hour}},
		Registries: Registries{Maven: Registry{Retry: retry}, Npm: NpmRegistry{Registry: Registry{Retry: retry}}, Container: ContainerRegistry{Provider: ProviderDocker, Retry: retry}},
	}
}

// Empties the variables that name the host's files, so a machine that sets
// one (a CI runner's XDG_CONFIG_HOME) does not change what Load resolves, and points HOME and SAURON_HOME at
// empty folders, so no test reads the developer's home or its configuration file.
func clearHostEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"NETRC", "MAVEN_SETTINGS", "NPM_CONFIG_USERCONFIG", "XDG_CONFIG_HOME"} {
		t.Setenv(name, "")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SAURON_HOME", t.TempDir())
}
