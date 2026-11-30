package main

import (
	"os"

	"github.com/raitonbl/sauron/cli/internal/cmd"
)

// exit kills the steps still running, whose process groups no signal to Sauron reaches, then exits.
func exit(state *cmd.State, status int) {
	state.KillGroups()
	os.Exit(status)
}

const (
	statusFailed    = 1
	statusUsage     = 2
	statusSignalled = 130
)

// exitStatus is the process's exit status for what the command returned and whether a signal ended it.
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
