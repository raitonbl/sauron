// Package model holds the data types of the projects module that its services and the modules above share.
package model

import (
	"time"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

type Summary struct {
	model.Project
	// The .feature files directly in the folder, counted, not parsed: what a run would find.
	NumberOfFeatures int
	// The marker's addedAt; a local project's is when its folder was last changed.
	AddedAt time.Time
	// Whether a Git project's clone holds preset files that differ from its commit's, which a fetch discards; Get's
	// only.
	PresetsChanged bool
}
