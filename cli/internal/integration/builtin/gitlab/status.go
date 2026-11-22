package gitlab

import (
	"errors"
	"fmt"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
)

// ErrNoEquivalentStatus is returned for a GitLab status with no Hecate equivalent,
// such as waiting_for_callback. The expectation that meets it fails naming it.
var ErrNoEquivalentStatus = errors.New("gitlab: status has no Hecate equivalent")

// statuses maps the status of a GitLab job or pipeline to Hecate's, as the
// specification's Service support tab defines it. Jobs and pipelines share it.
var statuses = map[string]provider.Status{
	"created":              provider.StatusPending,
	"pending":              provider.StatusPending,
	"preparing":            provider.StatusPending,
	"waiting_for_resource": provider.StatusPending,
	"scheduled":            provider.StatusPending,
	"running":              provider.StatusRunning,
	"canceling":            provider.StatusRunning,
	"manual":               provider.StatusWaiting,
	"success":              provider.StatusSucceeded,
	"failed":               provider.StatusFailed,
	"canceled":             provider.StatusCanceled,
	"skipped":              provider.StatusSkipped,
}

// toStatus returns the Hecate status of a GitLab job or pipeline status. The raw
// string is compared, since client-go has no constant for canceling or
// waiting_for_callback.
func toStatus(native string) (provider.Status, error) {
	s, ok := statuses[native]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrNoEquivalentStatus, native)
	}
	return s, nil
}
