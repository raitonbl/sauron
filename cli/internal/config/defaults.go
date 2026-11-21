package config

// defaults are the built-in values of the keys the specification gives one.
// The repository keys default to empty so that the environment
// (<PREFIX>_REPOSITORY_KIND, _URL, _TOKEN) can set them: viper reads the environment
// only for keys it knows.
var defaults = map[string]any{
	"repository.kind":                          "",
	"repository.url":                           "",
	"repository.token":                         "",
	"plugins.dir":                              "",
	"execution.job_timeout":                    "5m",
	"execution.workflow_timeout":               "60m",
	"execution.post_execution_cleanup.enabled": true,
	"execution.concurrency":                    1,
	"log.level":                                "info",
}
