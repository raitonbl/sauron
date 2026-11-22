package gitlab

import (
	"errors"
	"fmt"

	"github.com/delfimarime/hecate/cli/internal/integration/service"
)

// ErrNoEquivalentStatus is returned for a GitLab status with no Hecate equivalent,
// such as waiting_for_callback. The expectation that meets it fails naming it.
var ErrNoEquivalentStatus = errors.New("gitlab: status has no Hecate equivalent")

// statuses maps the status of a GitLab job or pipeline to Hecate's, as the
// specification's Service support tab defines it. Jobs and pipelines share it.
var statuses = map[string]service.Status{
	"created":              service.StatusPending,
	"pending":              service.StatusPending,
	"preparing":            service.StatusPending,
	"waiting_for_resource": service.StatusPending,
	"scheduled":            service.StatusPending,
	"running":              service.StatusRunning,
	"canceling":            service.StatusRunning,
	"manual":               service.StatusWaiting,
	"success":              service.StatusSucceeded,
	"failed":               service.StatusFailed,
	"canceled":             service.StatusCanceled,
	"skipped":              service.StatusSkipped,
}

// toStatus returns the Hecate status of a GitLab job or pipeline status. The raw
// string is compared, since client-go has no constant for canceling or
// waiting_for_callback.
func toStatus(native string) (service.Status, error) {
	s, ok := statuses[native]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrNoEquivalentStatus, native)
	}
	return s, nil
}
