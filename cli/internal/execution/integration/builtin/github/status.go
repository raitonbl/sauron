package github

import (
	"errors"
	"fmt"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

var errNoEquivalentStatus = errors.New(providerName + ": status has no Sauron equivalent")

// GitHub's status of a run or job that has stopped; its conclusion then says how.
const statusCompleted = "completed"

var statuses = map[string]service.Status{
	"queued":      service.StatusPending,
	"requested":   service.StatusPending,
	"pending":     service.StatusPending,
	"in_progress": service.StatusRunning,
	"waiting":     service.StatusWaiting,
}

var conclusions = map[string]service.Status{
	"success":   service.StatusSucceeded,
	"failure":   service.StatusFailed,
	"timed_out": service.StatusFailed,
	"cancelled": service.StatusCanceled,
	"skipped":   service.StatusSkipped,
}

func (s runSource) toStatus(status, conclusion string) (service.Status, error) {
	if status == statusCompleted {
		if s, ok := conclusions[conclusion]; ok {
			return s, nil
		}
		return "", fmt.Errorf("%w: conclusion %q", errNoEquivalentStatus, conclusion)
	}
	if s, ok := statuses[status]; ok {
		return s, nil
	}
	return "", fmt.Errorf("%w: status %q", errNoEquivalentStatus, status)
}
