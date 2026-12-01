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
	statusFailed    = 1
	statusUsage     = 2
	statusSignalled = 130
)

func exitStatus(err error, signalled bool) int {
	switch {
	case signalled:
		return statusSignalled
	case err == nil:
		return 0
	case cmd.IsUsage(err):
		return statusUsage
	default:
		return statusFailed
	}
}
