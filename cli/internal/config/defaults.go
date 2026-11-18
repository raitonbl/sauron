package config

// defaults are the built-in values of the keys the specification gives one.
var defaults = map[string]any{
	"plugins.dir":                              "",
	"execution.job_timeout":                    "5m",
	"execution.workflow_timeout":               "60m",
	"execution.post_execution_cleanup.enabled": true,
	"execution.concurrency":                    1,
	"log.level":                                "info",
}
