package fs

import (
	"path/filepath"
	"strings"
)

// Whether name is one element directly in a folder: no separator of any platform, not "." or "..", so a path joined
// from it stays in that folder.
func IsName(name string) bool {
	return name != "." && !strings.ContainsAny(name, `/\`) && filepath.IsLocal(name)
}
