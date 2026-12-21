package main

import (
	"os"

	"github.com/raitonbl/sauron/cli/internal/cmd"
)

// Steps run in process groups of their own, which no signal to Sauron reaches.
func killStepGroupsAndExit(state *cmd.ProcessState, status int) {
	state.KillStepGroups()
	os.Exit(status)
}

const (
	statusFailed      = 1
	statusErrored     = 2
	statusCancelled   = 3
	statusUsage       = 64
	statusUnreachable = 69
	statusSignalled   = 130
)

// A run's outcome is its status, a signal's cancel included; any other command a signal ends exits 130.
func exitStatus(err error, signalled bool) int {
	if err == nil {
		if signalled {
			return statusSignalled
		}
		return 0
	}
	kind := cmd.KindOf(err)
	if signalled && kind != cmd.KindCancelled {
		return statusSignalled
	}
	switch kind {
	case cmd.KindFailed:
		return statusFailed
	case cmd.KindErrored:
		return statusErrored
	case cmd.KindCancelled:
		return statusCancelled
	case cmd.KindUnreachable:
		return statusUnreachable
	default:
		return statusUsage
	}
}
