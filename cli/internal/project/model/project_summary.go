// Package model holds the data types of the projects module that its services and the modules above share.
package model

import (
	"time"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

type Summary struct {
	model.Project
	// The feature files a run would find, through the execution service's DiscoveryService, not parsed.
	NumberOfFeatures int
	// The marker's addedAt; zero for a local project.
	AddedAt time.Time
}
