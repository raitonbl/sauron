package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/process"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/pkg/procgroup"
)

func TestWithDrain(t *testing.T) {
	tests := []struct {
		name      string
		opts      func(closed <-chan struct{}, state *ProcessState) []Option
		wantDrain func(closed <-chan struct{}, state *ProcessState) *drain
	}{
		{
			name:      "no option, no drain",
			opts:      func(<-chan struct{}, *ProcessState) []Option { return nil },
			wantDrain: func(<-chan struct{}, *ProcessState) *drain { return nil },
		},
		{
			name: "the drain carries the channel and the state",
			opts: func(closed <-chan struct{}, state *ProcessState) []Option {
				return []Option{WithDrain(closed, state)}
			},
			wantDrain: func(closed <-chan struct{}, state *ProcessState) *drain {
				return &drain{drainRequested: closed, state: state}
			},
		},
		{
			name: "a nil state is kept nil",
			opts: func(closed <-chan struct{}, _ *ProcessState) []Option {
				return []Option{WithDrain(closed, nil)}
			},
			wantDrain: func(closed <-chan struct{}, _ *ProcessState) *drain {
				return &drain{drainRequested: closed}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			closed := make(chan struct{})
			var state ProcessState

			// Act
			got := newOptions(tt.opts(closed, &state))

			// Assert
			assert.Equal(t, tt.wantDrain(closed, &state), got.drain)
		})
	}
}

func TestNewOptions(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "one drain for every reader"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var state ProcessState
			o := newOptions([]Option{WithDrain(make(chan struct{}), &state)})

			// Act
			o2 := o
			o.drain.state.setActivity(Serving)

			// Assert
			assert.Same(t, o.drain, o2.drain)
			assert.Equal(t, Serving, o2.drain.state.Activity())
		})
	}
}

func TestProcessStateActivity(t *testing.T) {
	tests := []struct {
		name  string
		state func() *ProcessState
		want  Activity
	}{
		{name: "a nil state is Idle", state: func() *ProcessState { return nil }, want: Idle},
		{name: "a new state is Idle", state: func() *ProcessState { return &ProcessState{} }, want: Idle},
		{name: "a stored activity is loaded", state: func() *ProcessState {
			var s ProcessState
			s.setActivity(Running)
			return &s
		}, want: Running},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := tt.state()

			// Act
			got := s.Activity()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestProcessStateStepGroups(t *testing.T) {
	tests := []struct {
		name     string
		state    *ProcessState
		wantSame bool
	}{
		{name: "a nil state hands a fresh value each time", state: nil, wantSame: false},
		{name: "a state hands its one value", state: &ProcessState{}, wantSame: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			first, second := tt.state.StepGroups(), tt.state.StepGroups()

			// Assert
			require.NotNil(t, first)
			require.NotNil(t, second)
			assert.Equal(t, tt.wantSame, first == second)
		})
	}
}

func TestProcessStateKillStepGroups(t *testing.T) {
	tests := []struct {
		name       string
		state      *ProcessState
		wantKilled bool
	}{
		{name: "a nil state kills nothing", state: nil, wantKilled: false},
		{name: "a state kills the steps it runs", state: &ProcessState{}, wantKilled: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			pid := runStepIgnoringSIGTERM(t, tt.state.StepGroups())

			// Act
			tt.state.KillStepGroups()

			// Assert
			assert.Equal(t, tt.wantKilled, goneWithin(pid, time.Second))
		})
	}
}

func runStepIgnoringSIGTERM(t *testing.T, groups *procgroup.Registry) int {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "pid")
	step := service.Command{Path: "sh", Args: []string{"-c", `trap "" TERM; echo $$ > "$1"; exec sleep 60`, "sh", pidFile}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = process.New(config.Commands{MaxOutput: 1024}, "SAURON", groups).Run(context.WithoutCancel(t.Context()), step)
	}()
	require.Eventually(t, func() bool {
		b, err := os.ReadFile(pidFile)
		return err == nil && strings.HasSuffix(string(b), "\n")
	}, 5*time.Second, 10*time.Millisecond)
	b, err := os.ReadFile(pidFile)
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		<-done
	})
	return pid
}

func goneWithin(pid int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}
