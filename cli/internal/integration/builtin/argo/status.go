package argo

import (
	"errors"
	"fmt"

	"github.com/delfimarime/hecate/cli/internal/workflow"
)

// ErrNoEquivalentStatus is returned for an Argo phase with no status in the model.
var ErrNoEquivalentStatus = errors.New("argo: phase with no equivalent status")

// The node types that are steps; the others (Steps, StepGroup, DAG, TaskGroup) only
// structure the workflow. A Retry node stands for the attempts it holds.
const (
	nodePod     = "Pod"
	nodeSuspend = "Suspend"
	nodeRetry   = "Retry"
)

// isStep reports whether a node of type t is a job of the model.
func isStep(t string) bool {
	switch t {
	case nodePod, "Container", nodeSuspend, nodeRetry, "HTTP", "Plugin", "Skipped":
		return true
	default:
		return false
	}
}

// phases are the Argo phases, nodes' and workflows', in the model.
var phases = map[string]workflow.Status{
	"":          workflow.StatusPending,
	"Pending":   workflow.StatusPending,
	"Running":   workflow.StatusRunning,
	"Succeeded": workflow.StatusSucceeded,
	"Failed":    workflow.StatusFailed,
	"Error":     workflow.StatusFailed,
	"Skipped":   workflow.StatusSkipped,
	"Omitted":   workflow.StatusSkipped,
}

// toStatus returns the status of an Argo phase. A running phase is WAITING when
// waiting is set: a suspend step waits for a user.
func toStatus(phase string, waiting bool) (workflow.Status, error) {
	st, ok := phases[phase]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrNoEquivalentStatus, phase)
	}
	if st == workflow.StatusRunning && waiting {
		return workflow.StatusWaiting, nil
	}
	return st, nil
}
