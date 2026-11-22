package github

import (
	"errors"
	"fmt"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
)

// ErrNoEquivalentStatus is returned for a GitHub status or conclusion with no Hecate
// equivalent, such as neutral. The expectation that meets it fails naming it.
var ErrNoEquivalentStatus = errors.New("github: status has no Hecate equivalent")

// GitHub's status of a run or job that has stopped; its conclusion then says how.
const statusCompleted = "completed"

// statuses maps the status of a GitHub run or job that has not completed to
// Hecate's, as the specification's Service support tab defines it.
var statuses = map[string]provider.Status{
	"queued":      provider.StatusPending,
	"requested":   provider.StatusPending,
	"pending":     provider.StatusPending,
	"in_progress": provider.StatusRunning,
	"waiting":     provider.StatusWaiting,
}

// conclusions maps the conclusion of a completed run or job to Hecate's status.
var conclusions = map[string]provider.Status{
	"success":   provider.StatusSucceeded,
	"failure":   provider.StatusFailed,
	"timed_out": provider.StatusFailed,
	"cancelled": provider.StatusCanceled,
	"skipped":   provider.StatusSkipped,
}

// toStatus returns the Hecate status of a GitHub run or job, from its status and,
// once completed, its conclusion. Runs and jobs share it.
func toStatus(status, conclusion string) (provider.Status, error) {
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
