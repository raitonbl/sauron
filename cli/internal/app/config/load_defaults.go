package config

import (
	"runtime"
	"strings"
)

// The repository keys default to empty so the environment (<PREFIX>_REPOSITORY_KIND, _URL, _TOKEN)
// can set them: viper reads the environment only for keys it knows.
var defaults = map[string]any{
	"repository.kind":                          "",
	"repository.url":                           "",
	"repository.token":                         "",
	"repository.commit_message":                "test(sauron): change made by sauron-cli execution {{ .Execution.Name }} ({{ .Execution.ID }})",
	"execution.scenario_timeout":               "30m",
	"execution.post_execution_cleanup.enabled": true,
	"log.level":                                "info",
	"http.tls.ca_file":                         "",
	"http.tls.insecure_skip_verify":            false,
	"http.proxy.url":                           "",
	"http.proxy.username":                      "",
	"http.proxy.password":                      "",
	"http.proxy.no_proxy":                      []string{},
	"http.download.max_attempts":               3,
	"http.download.backoff":                    "2s",
	"http.download.max_size":                   "1GiB",
	"http.download.connect_timeout":            "10s",
	"http.download.read_timeout":               "30s",
	"archive.max_extracted_size":               "2GiB",
	"archive.max_entries":                      100000,
	"registries.maven.server":                  "",
	"registries.maven.pull_wait":               "1m",
	"registries.npm.server":                    "",
	"registries.npm.pull_wait":                 "1m",
	"registries.npm.client":                    ClientAuto,
	"registries.container.provider":            ProviderDocker,
	"registries.container.pull_wait":           "1m",
	"registries.container.platform":            platformDefault(runtime.GOARCH),
	"execution.commands.environment":           []string{},
	"execution.commands.max_output":            "1MiB",
	"execution.logs.max_size":                  "64MiB",
	"execution.poll.initial":                   "1s",
	"execution.poll.max":                       "5s",
	"archive.max_saved_entry_size":             "1MiB",
	"registries.maven.max_attempts":            3,
	"registries.maven.backoff":                 "2s",
	"registries.npm.max_attempts":              3,
	"registries.npm.backoff":                   "2s",
	"registries.container.max_attempts":        3,
	"registries.container.backoff":             "2s",
	"web.work_directory":                       "",
	"web.port":                                 DefaultWebPort,
	"web.execution_cache.number_of_records":    10,
	"web.execution_cache.maximum_duration":     "72h",
}

// Default to empty so the environment can set them (<PREFIX>_HTTP_SERVERS_<NAME>_SECURITY_PASSWORD).
var serverKeys = []string{
	"url", "security.type", "security.username", "security.password", "security.token", "security.header", "security.value", "security.server",
}

func platformDefault(arch string) string {
	return "linux/" + arch
}

func homeDefault(envPrefix string) string {
	return "~/." + strings.ToLower(envPrefix)
}
