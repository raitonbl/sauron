package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// writeFiles writes files, by slash-separated path, under a new temporary directory and
// returns it.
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

// validConfiguration is the smallest configuration that validates: what the defaults would
// have set and no key of the file.
func validConfiguration() Configuration {
	retry := Retry{MaxAttempts: 1}
	return Configuration{
		HTTP:       HTTP{Download: Download{Retry: Retry{MaxAttempts: 1}}},
		Execution:  Execution{Logs: Logs{MaxSize: 1}, Poll: Poll{Initial: time.Second, Max: time.Second}},
		Archive:    Archive{MaxSavedEntrySize: 1},
		Registries: Registries{Maven: Registry{Retry: retry}, Npm: NpmRegistry{Registry: Registry{Retry: retry}}, Container: ContainerRegistry{Provider: ProviderDocker, Retry: retry}},
	}
}
