package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
)

// Plugin is an external plugin the configuration declares. viper lowercases map keys,
// so its name and the keys of its settings reach the plugin in lower case.
type Plugin struct {
	// File is the plugin binary: absolute, or relative to PluginHome.
	File     string         `mapstructure:"file"`
	Settings map[string]any `mapstructure:"settings"`
}

// PluginHome is where relative plugin files are: <Home>/plugin.
func (c Configuration) PluginHome() string {
	return filepath.Join(c.Home, "plugin")
}

// pluginNames returns the names of the plugins, sorted.
func (c Configuration) pluginNames() []string {
	names := make([]string, 0, len(c.Plugins))
	for name := range c.Plugins {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (c Configuration) validatePlugins() error {
	var errs []error
	for _, name := range c.pluginNames() {
		switch {
		case name == "":
			errs = append(errs, errors.New("a plugin has no name"))
		case c.Plugins[name].File == "":
			errs = append(errs, fmt.Errorf("plugin %q: file is required", name))
		}
	}
	return errors.Join(errs...)
}
