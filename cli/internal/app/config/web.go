package config

import (
	"errors"
	"fmt"
	"path/filepath"
)

// Fixed rather than free, so the web app's address can be bookmarked.
const DefaultWebPort = 7878

type Web struct {
	// The folder whose direct subdirectories are the collections the web app runs.
	WorkDirectory string `mapstructure:"work_directory"`
	Port int `mapstructure:"port"`
}

// Relative is refused: the web app's root would move with the folder it is started from.
func (w Web) validate() error {
	var errs []error
	if !filepath.IsAbs(w.WorkDirectory) {
		errs = append(errs, fmt.Errorf("web.work_directory %q: not an absolute path or one under ~/", w.WorkDirectory))
	}
	if w.Port < 1 || w.Port > 65535 {
		errs = append(errs, fmt.Errorf("web.port %d: must be between 1 and 65535", w.Port))
	}
	return errors.Join(errs...)
}
