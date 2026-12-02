package argo

import (
	"errors"
	"fmt"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

var errNoEquivalentStatus = errors.New(providerName + ": phase with no equivalent status")

// The node types that are steps; the others (Steps, StepGroup, DAG, TaskGroup) only
// structure the workflow. A Retry node stands for the attempts it holds.
const (
	nodePod     = "Pod"
	nodeSuspend = "Suspend"
	nodeRetry   = "Retry"
)

func (wf *Workflow) isStep(t string) bool {
	switch t {
	case nodePod, "Container", nodeSuspend, nodeRetry, "HTTP", "Plugin", "Skipped":
		return true
	default:
		return false
	}
}

var phases = map[string]service.Status{
	"":          service.StatusPending,
	"Pending":   service.StatusPending,
	"Running":   service.StatusRunning,
	"Succeeded": service.StatusSucceeded,
	"Failed":    service.StatusFailed,
	"Error":     service.StatusFailed,
	"Skipped":   service.StatusSkipped,
	"Omitted":   service.StatusSkipped,
}

// A running phase is WAITING when waiting is set: a suspend step waits for a user.
func toStatus(phase string, waiting bool) (service.Status, error) {
	st, ok := phases[phase]
	if !ok {
		return "", fmt.Errorf("%w: %s", errNoEquivalentStatus, phase)
	}
	if st == service.StatusRunning && waiting {
		return service.StatusWaiting, nil
	}
	return st, nil
}
