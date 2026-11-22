package config

import "strings"

// BuildInfo identifies the binary: the values cmd/main.go receives through -ldflags.
type BuildInfo struct {
	Name    string
	Version string
	Hash    string
}

// EnvPrefix is the prefix of the environment variables the configuration reads: the
// application's name in upper case, '-' and '.' replaced by '_' (sauron => SAURON).
func (b BuildInfo) EnvPrefix() string {
	return strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(b.Name))
}
