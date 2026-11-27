package config

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
)

// Plugin's name and the keys of its settings reach it in lower case: viper lowercases map keys. The
// plugin host checks the settings against the plugin's schema; Load does not.
type Plugin struct {
	File     string         `mapstructure:"file"`
	Settings map[string]any `mapstructure:"settings"`
}

func (c Configuration) PluginHome() string {
	return filepath.Join(c.Home, "plugin")
}

func (c Configuration) validatePlugins() error {
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(c.Plugins)) {
		switch {
		case name == "":
			errs = append(errs, errors.New("a plugin has no name"))
		case c.Plugins[name].File == "":
			errs = append(errs, fmt.Errorf("plugin %q: file is required", name))
		}
	}
	return errors.Join(errs...)
}
