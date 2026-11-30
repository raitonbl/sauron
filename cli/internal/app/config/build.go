package config

import "strings"

type BuildInfo struct {
	Name    string
	Version string
	Hash    string
}

// The application's name in upper case, '-' and '.' replaced by '_' (sauron => SAURON).
func (b BuildInfo) EnvPrefix() string {
	return strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(b.Name))
}
