package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/cmd"
	"github.com/raitonbl/sauron/cli/internal/integration/builtin/process"
	"github.com/raitonbl/sauron/cli/internal/integration/service"
)

func TestEscalatingSignals(t *testing.T) {
	sigint, sigterm := os.Interrupt, syscall.SIGTERM
	tests := []struct {
		name          string
		activity      cmd.Activity
		signals       []os.Signal
		cancelParent  bool
		wantDrained   bool
		wantCancelled bool
		wantForced    bool
	}{
		{name: "idle: SIGINT cancels", activity: cmd.Idle, signals: []os.Signal{sigint}, wantCancelled: true},
		{name: "idle: SIGTERM cancels", activity: cmd.Idle, signals: []os.Signal{sigterm}, wantCancelled: true},
		{name: "running: SIGINT drains", activity: cmd.Running, signals: []os.Signal{sigint}, wantDrained: true},
		{name: "running: SIGTERM cancels", activity: cmd.Running, signals: []os.Signal{sigterm}, wantCancelled: true},
		{name: "running: SIGINT then SIGINT cancels", activity: cmd.Running, signals: []os.Signal{sigint, sigint}, wantDrained: true, wantCancelled: true},
		{name: "running: SIGINT then SIGTERM cancels", activity: cmd.Running, signals: []os.Signal{sigint, sigterm}, wantDrained: true, wantCancelled: true},
		{name: "serving: SIGINT drains", activity: cmd.Serving, signals: []os.Signal{sigint}, wantDrained: true},
		{name: "serving: SIGTERM drains", activity: cmd.Serving, signals: []os.Signal{sigterm}, wantDrained: true},
		{name: "serving: SIGTERM then SIGINT cancels", activity: cmd.Serving, signals: []os.Signal{sigterm, sigint}, wantDrained: true, wantCancelled: true},
		{name: "serving: SIGTERM then SIGTERM cancels", activity: cmd.Serving, signals: []os.Signal{sigterm, sigterm}, wantDrained: true, wantCancelled: true},
		{name: "idle: the parent's cancel cancels, without a drain", activity: cmd.Idle, cancelParent: true, wantCancelled: true},
		{name: "idle: no signal neither drains nor cancels", activity: cmd.Idle},
		{name: "idle: SIGINT then SIGINT forces", activity: cmd.Idle, signals: []os.Signal{sigint, sigint}, wantCancelled: true, wantForced: true},
		{name: "idle: SIGTERM then SIGTERM forces", activity: cmd.Idle, signals: []os.Signal{sigterm, sigterm}, wantCancelled: true, wantForced: true},
		{name: "running: a third SIGINT forces", activity: cmd.Running, signals: []os.Signal{sigint, sigint, sigint}, wantDrained: true, wantCancelled: true, wantForced: true},
		{name: "serving: a third SIGINT forces", activity: cmd.Serving, signals: []os.Signal{sigint, sigint, sigint}, wantDrained: true, wantCancelled: true, wantForced: true},
		{name: "serving: a third SIGTERM forces", activity: cmd.Serving, signals: []os.Signal{sigterm, sigterm, sigterm}, wantDrained: true, wantCancelled: true, wantForced: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				parent, cancel := context.WithCancel(t.Context())
				defer cancel()
				signals := make(chan os.Signal, 1)
				t.Cleanup(func() { close(signals) })
				forced := false
				ctx, drain := escalate(parent, signals, func() cmd.Activity { return tt.activity }, func() { forced = true })

				// Act
				for _, s := range tt.signals {
					signals <- s
					synctest.Wait()
				}
				if tt.cancelParent {
					cancel()
					synctest.Wait()
				}

				// Assert
				assert.Equal(t, tt.wantDrained, closed(drain), "drained")
				assert.Equal(t, tt.wantCancelled, ctx.Err() != nil, "cancelled")
				assert.Equal(t, tt.wantForced, forced, "forced")
			})
		})
	}
}

// TestEscalatingSignalsListens sends the process a real SIGTERM, which escalatingSignals turns
// into a cancel without a drain.
func TestEscalatingSignalsListens(t *testing.T) {
	// Arrange
	ctx, drain := escalatingSignals(t.Context(), (*cmd.State)(nil).Load, func() {}, syscall.SIGTERM)

	// Act
	require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))

	// Assert
	<-ctx.Done()
	assert.False(t, closed(drain), "drained")
}

const (
	forcedExitActivity = "SAURON_TEST_FORCED_EXIT_ACTIVITY"
	forcedExitPidFile  = "SAURON_TEST_FORCED_EXIT_PID_FILE"
	signalSpacing      = 50 * time.Millisecond
)

// TestForcedExitKillsStepGroups runs TestForcedExitHelper in a process of its own, whose step
// ignores SIGTERM, and forces its exit: the process exits 130 and leaves no step running.
func TestForcedExitKillsStepGroups(t *testing.T) {
	sigint, sigterm := os.Interrupt, syscall.SIGTERM
	tests := []struct {
		name       string
		activity   cmd.Activity
		signals    []os.Signal
		wantStatus int
	}{
		{name: "the second signal outside a run", activity: cmd.Idle, signals: []os.Signal{sigint, sigint}, wantStatus: 130},
		{name: "the second SIGTERM outside a run", activity: cmd.Idle, signals: []os.Signal{sigterm, sigterm}, wantStatus: 130},
		{name: "the third signal during a run", activity: cmd.Running, signals: []os.Signal{sigint, sigint, sigint}, wantStatus: 130},
		{name: "the third signal during the server's wait", activity: cmd.Serving, signals: []os.Signal{sigint, sigint, sigint}, wantStatus: 130},
		{name: "the third SIGTERM during the server's wait", activity: cmd.Serving, signals: []os.Signal{sigterm, sigterm, sigterm}, wantStatus: 130},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			pidFile := filepath.Join(t.TempDir(), "pid")
			helper := startForcedExitHelper(t, tt.activity, pidFile)
			require.Eventually(t, written(pidFile), 10*time.Second, 10*time.Millisecond)
			pid := pidIn(t, pidFile)

			// Act
			for _, s := range tt.signals {
				require.NoError(t, helper.Signal(s))
				// Two identical signals still pending are one: the kernel and the runtime merge them.
				time.Sleep(signalSpacing)
			}
			state, err := helper.Wait()

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, state.ExitCode())
			assert.Eventually(t, func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }, 5*time.Second, 10*time.Millisecond)
		})
	}
}

// TestForcedExitHelper is TestForcedExitKillsStepGroups's process: it runs a step that ignores
// SIGTERM under the process's signal handling, as main does.
func TestForcedExitHelper(t *testing.T) {
	activity, ok := os.LookupEnv(forcedExitActivity)
	if !ok {
		t.Skip("run by TestForcedExitKillsStepGroups")
	}
	a, err := strconv.Atoi(activity)
	require.NoError(t, err)
	var state cmd.State
	ctx, _ := escalatingSignals(t.Context(), func() cmd.Activity { return cmd.Activity(a) }, forcedExit(&state), os.Interrupt, syscall.SIGTERM)
	step := service.Command{Path: "sh", Args: []string{"-c", `trap "" TERM; echo $$ > "$1"; exec sleep 60`, "sh", os.Getenv(forcedExitPidFile)}}

	_, err = process.New(config.Commands{MaxOutput: 1024}, "SAURON", state.Groups()).Run(ctx, step)

	t.Fatalf("the step returned before a forced exit: %v", err)
}

// startForcedExitHelper starts this test binary on TestForcedExitHelper alone, and kills it if
// the test ends first.
func startForcedExitHelper(t *testing.T, activity cmd.Activity, pidFile string) *os.Process {
	t.Helper()
	env := append(os.Environ(), forcedExitActivity+"="+strconv.Itoa(int(activity)), forcedExitPidFile+"="+pidFile)
	p, err := os.StartProcess(os.Args[0], []string{os.Args[0], "-test.run=^TestForcedExitHelper$"}, &os.ProcAttr{
		Env: env, Files: []*os.File{nil, os.Stderr, os.Stderr},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = p.Kill() })
	return p
}

func written(path string) func() bool {
	return func() bool {
		b, err := os.ReadFile(path)
		return err == nil && strings.HasSuffix(string(b), "\n")
	}
}

func pidIn(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	require.NoError(t, err)
	return pid
}
