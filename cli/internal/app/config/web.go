package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

// Fixed rather than free, so the web app's address can be bookmarked.
const DefaultWebPort = 7878

type Web struct {
	// The folder whose direct subdirectories are the collections the web app runs.
	WorkDirectory  string         `mapstructure:"work_directory"`
	Port           int            `mapstructure:"port"`
	ExecutionCache ExecutionCache `mapstructure:"execution_cache"`
}

// A finished execution is kept while it is among the NumberOfRecords newest of its project and finished less than
// MaximumDuration ago.
type ExecutionCache struct {
	NumberOfRecords int           `mapstructure:"number_of_records"`
	MaximumDuration time.Duration `mapstructure:"maximum_duration"`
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
	if w.ExecutionCache.NumberOfRecords < 1 {
		errs = append(errs, fmt.Errorf("web.execution_cache.number_of_records %d: must be at least 1", w.ExecutionCache.NumberOfRecords))
	}
	if w.ExecutionCache.MaximumDuration <= 0 {
		errs = append(errs, fmt.Errorf("web.execution_cache.maximum_duration %s: must be positive", w.ExecutionCache.MaximumDuration))
	}
	return errors.Join(errs...)
}
