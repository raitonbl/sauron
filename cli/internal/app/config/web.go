package config

import (
	"fmt"
	"path/filepath"
)

type Web struct {
	// The folder whose direct subdirectories are the collections the web app runs.
	WorkDirectory string `mapstructure:"work_directory"`
}

// Relative is refused: the web app's root would move with the folder it is started from.
func (w Web) validate() error {
	if !filepath.IsAbs(w.WorkDirectory) {
		return fmt.Errorf("web.work_directory %q: not an absolute path or one under ~/", w.WorkDirectory)
	}
	return nil
}
