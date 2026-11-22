package github

import (
	"errors"
	"fmt"

	"github.com/delfimarime/hecate/cli/internal/workflow"
)

// ErrNoEquivalentStatus is returned for a GitHub status or conclusion with no Hecate
// equivalent, such as neutral. The expectation that meets it fails naming it.
var ErrNoEquivalentStatus = errors.New("github: status has no Hecate equivalent")

// GitHub's status of a run or job that has stopped; its conclusion then says how.
const statusCompleted = "completed"

// statuses maps the status of a GitHub run or job that has not completed to
// Hecate's, as the specification's Service support tab defines it.
var statuses = map[string]workflow.Status{
	"queued":      workflow.StatusPending,
	"requested":   workflow.StatusPending,
	"pending":     workflow.StatusPending,
	"in_progress": workflow.StatusRunning,
	"waiting":     workflow.StatusWaiting,
}

// conclusions maps the conclusion of a completed run or job to Hecate's status.
var conclusions = map[string]workflow.Status{
	"success":   workflow.StatusSucceeded,
	"failure":   workflow.StatusFailed,
	"timed_out": workflow.StatusFailed,
	"cancelled": workflow.StatusCanceled,
	"skipped":   workflow.StatusSkipped,
}

// toStatus returns the Hecate status of a GitHub run or job, from its status and,
// once completed, its conclusion. Runs and jobs share it.
func toStatus(status, conclusion string) (workflow.Status, error) {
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
