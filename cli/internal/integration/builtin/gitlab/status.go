package gitlab

import (
	"errors"
	"fmt"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// The expectation that meets it fails naming it.
var ErrNoEquivalentStatus = errors.New(providerName + ": status has no Sauron equivalent")

// As the specification's Service support tab defines it. Jobs and pipelines share it.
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

// The raw string is compared, since client-go has no constant for canceling or
// waiting_for_callback.
func toStatus(native string) (service.Status, error) {
	s, ok := statuses[native]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrNoEquivalentStatus, native)
	}
	return s, nil
}
