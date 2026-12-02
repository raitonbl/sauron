package model

// File is the configuration's plugin file as written; Settings are nil when the graph does not resolve them.
type Plugin struct {
	Alias       string
	Name        string
	Description string
	Version     string
	Kind        string
	File        string
	Settings    []PluginSetting
}

// One schema leaf that has a value, by its dotted Key. Value is a string, a float64, a
// bool or a []any of strings, and always nil when Sensitive.
type PluginSetting struct {
	Key       string
	Value     any
	Sensitive bool
}
