package github

import (
	"errors"
	"fmt"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// ErrNoEquivalentStatus is returned for a GitHub status or conclusion with no Sauron
// equivalent, such as neutral. The expectation that meets it fails naming it.
var ErrNoEquivalentStatus = errors.New("github: status has no Sauron equivalent")

// GitHub's status of a run or job that has stopped; its conclusion then says how.
const statusCompleted = "completed"

// statuses maps the status of a GitHub run or job that has not completed to
// Sauron's, as the specification's Service support tab defines it.
var statuses = map[string]service.Status{
	"queued":      service.StatusPending,
	"requested":   service.StatusPending,
	"pending":     service.StatusPending,
	"in_progress": service.StatusRunning,
	"waiting":     service.StatusWaiting,
}

// conclusions maps the conclusion of a completed run or job to Sauron's status.
var conclusions = map[string]service.Status{
	"success":   service.StatusSucceeded,
	"failure":   service.StatusFailed,
	"timed_out": service.StatusFailed,
	"cancelled": service.StatusCanceled,
	"skipped":   service.StatusSkipped,
}

// toStatus returns the Sauron status of a GitHub run or job, from its status and,
// once completed, its conclusion. Runs and jobs share it.
func toStatus(status, conclusion string) (service.Status, error) {
	if status == statusCompleted {
		if s, ok := conclusions[conclusion]; ok {
			return s, nil
		}
		return "", fmt.Errorf("%w: conclusion %q", ErrNoEquivalentStatus, conclusion)
	}
	if s, ok := statuses[status]; ok {
		return s, nil
	}
	return "", fmt.Errorf("%w: status %q", ErrNoEquivalentStatus, status)
}
