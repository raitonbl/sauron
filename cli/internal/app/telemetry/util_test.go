package telemetry

import "github.com/delfimarime/sauron/cli/internal/app/config"

var build = config.BuildInfo{Name: "sauron", Version: "0.0.1-SNAPSHOT"}

// newConfiguration returns the configuration that logs at level.
func newConfiguration(level string) config.Configuration {
	return config.Configuration{Log: config.Log{Level: level}}
}
