package argo

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

func TestMatchesRef(t *testing.T) {
	tests := []struct {
		ref, name string
		want      bool
	}{
		{"build", "build", true},
		{"build", "build(0:linux)", true},
		{"build", "build-docs", false},
		{"build", "build-docs(0:linux)", false},
		{"build[linux]", "build(0:linux)", true},
		{"build[linux]", "build(1:darwin)", false},
		{"build[linux]", "build", false},
		{"build[linux", "build(0:linux)", false},
	}
	for _, tt := range tests {
		t.Run(tt.ref+" names "+tt.name, func(t *testing.T) {
			// Arrange
			ref, name := tt.ref, tt.name

			// Act
			got := runSource{}.Match(ref, name)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCompareTimes(t *testing.T) {
	tests := []struct {
		name string
		a, b *time.Time
		want int
	}{
		{name: "both missing", want: 0},
		{name: "the first missing goes last", b: minutesAfterStart(1), want: 1},
		{name: "the second missing goes last", a: minutesAfterStart(1), want: -1},
		{name: "the earlier goes first", a: minutesAfterStart(1), b: minutesAfterStart(2), want: -1},
		{name: "the later goes last", a: minutesAfterStart(2), b: minutesAfterStart(1), want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := (&Workflow{}).compareTimes(tt.a, tt.b)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEngineRequire(t *testing.T) {
	tests := []struct {
		name    string
		engine  func(*testing.T) (*Engine, *MockBasedClient)
		wantErr error
	}{
		{name: "no workflow yet", engine: newEngine, wantErr: lifecycle.ErrNoWorkflow},
		{name: "a submitted workflow", engine: newWorkflowEngine},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, _ := tt.engine(t)

			// Act
			err := e.RequireRun()

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestRunSourceLog(t *testing.T) {
	retry := Node{ID: "r", DisplayName: "deploy", Type: nodeRetry, Children: []string{"r0", "r1"}}
	logOf := func(pod string) func(*MockBasedClient) {
		return func(c *MockBasedClient) {
			c.On("Log", mock.Anything, testWorkflow, pod, mock.Anything).Return("built ok\n", nil)
		}
	}
	tests := []struct {
		name  string
		key   string
		setup func(*MockBasedClient)
		want  string
	}{
		{name: "a step's pod", key: "b", setup: logOf("ci-x7k2p-build-1696979478"), want: "built ok\n"},
		{name: "the last attempt of a step with retries", key: "r", setup: logOf(testWorkflowIn("").podName(pod("r1", "deploy(1)", ""))), want: "built ok\n"},
		{name: "a step with no pod", key: "a", setup: func(*MockBasedClient) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, c := newWorkflowEngine(t)
			w := testWorkflowIn("Running", pod("b", "build", "Succeeded"), retry, pod("r0", "deploy(0)", "Failed"), pod("r1", "deploy(1)", "Failed"), Node{ID: "a", Type: nodeSuspend})
			c.On("Workflow", mock.Anything, testWorkflow).Return(w, nil)
			tt.setup(c)
			var got bytes.Buffer

			// Act
			err := runSource{e}.Log(t.Context(), testWorkflow, expect.Job{Key: tt.key}, &got)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.String())
		})
	}
}

func TestRunSourceFailsToRead(t *testing.T) {
	tests := []struct {
		name string
		read func(context.Context, runSource) error
	}{
		{"the run", func(ctx context.Context, s runSource) error { _, err := s.Run(ctx, testWorkflow); return err }},
		{"the jobs", func(ctx context.Context, s runSource) error { _, err := s.Jobs(ctx, testWorkflow, true); return err }},
		{"a log", func(ctx context.Context, s runSource) error {
			return s.Log(ctx, testWorkflow, expect.Job{Key: "b"}, io.Discard)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, c := newWorkflowEngine(t)
			c.On("Workflow", mock.Anything, testWorkflow).Return(nil, errBoom)

			// Act
			err := tt.read(t.Context(), runSource{e})

			// Assert
			require.ErrorIs(t, err, errBoom)
		})
	}
}

func TestEngineJobLogShouldContain(t *testing.T) {
	inBubble(t, func(t *testing.T, ctx context.Context) {
		// Arrange
		e, c := newWorkflowEngine(t)
		c.On("Workflow", mock.Anything, testWorkflow).Return(testWorkflowIn("Succeeded", pod("b", "build", "Succeeded")), nil)
		c.On("Log", mock.Anything, testWorkflow, "ci-x7k2p-build-1696979478", mock.Anything).Return("built 1.2.0\n", nil)

		// Act
		err := e.JobLogShouldContain(ctx, "build", "1.2.0")

		// Assert
		require.NoError(t, err)
	})
}
