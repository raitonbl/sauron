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

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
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
			got := source{}.Match(ref, name)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestToRun(t *testing.T) {
	waiting := Node{ID: "s", Type: nodeSuspend, Phase: "Running"}
	tests := []struct {
		name    string
		wf      *Workflow
		want    expect.Run
		wantErr error
	}{
		{name: "running", wf: wf("Running", pod("p", "build", "Running")), want: expect.Run{Status: service.StatusRunning}},
		{name: "waiting on a suspend step", wf: wf("Running", waiting), want: expect.Run{Status: service.StatusWaiting}},
		{name: "an unknown phase", wf: wf("Unknown"), wantErr: ErrNoEquivalentStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w := tt.wf

			// Act
			got := toRun(w)

			// Assert
			require.ErrorIs(t, got.StatusErr, tt.wantErr)
			got.StatusErr = nil
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestToRunTakesTheDurationOnceFinished(t *testing.T) {
	// Arrange
	w := wf("Succeeded")
	w.Status.StartedAt, w.Status.FinishedAt = at(1), at(6)

	// Act
	got := toRun(w)

	// Assert
	assert.Equal(t, expect.Run{Status: service.StatusSucceeded, Duration: 5 * time.Minute}, got)
}

func TestToJobs(t *testing.T) {
	// Arrange
	build := pod("b", "build", "Succeeded")
	build.StartedAt, build.FinishedAt = at(0), at(3)
	test := pod("t", "test", "Running")
	test.StartedAt = at(4)
	lint := pod("l", "lint", "Pending")
	retry := Node{ID: "r", DisplayName: "deploy", Type: nodeRetry, Phase: "Failed", Children: []string{"r0", "r1"}, StartedAt: at(5), FinishedAt: at(9)}
	attempt0, attempt1 := pod("r0", "deploy(0)", "Failed"), pod("r1", "deploy(1)", "Failed")
	group := Node{ID: "g", DisplayName: "[0]", Type: "StepGroup", Phase: "Running"}
	approve := Node{ID: "a", DisplayName: "approve", Type: nodeSuspend, Phase: "Running", TemplateName: "approve", StartedAt: at(2)}
	w := wf("Running", build, test, lint, retry, attempt0, attempt1, group, approve)
	w.Spec.Templates = []Template{{Name: "approve", Suspend: &Suspend{}}}

	// Act
	got := toJobs(w)

	// Assert
	assert.Equal(t, []expect.Job{
		{Key: "b", Name: "build", Status: service.StatusSucceeded, Start: service.StartAuto, StartedAt: at(0), FinishedAt: at(3), Duration: 3 * time.Minute},
		{Key: "a", Name: "approve", Status: service.StatusWaiting, Start: service.StartManual, StartedAt: at(2)},
		{Key: "t", Name: "test", Status: service.StatusRunning, Start: service.StartAuto, StartedAt: at(4)},
		{Key: "r", Name: "deploy", Status: service.StatusFailed, Start: service.StartAuto, StartedAt: at(5), FinishedAt: at(9), Duration: 4 * time.Minute},
		{Key: "l", Name: "lint", Status: service.StatusPending, Start: service.StartAuto},
	}, got, "steps in the order they started, the not started last; no structure, no attempts")
}

func TestCompareTimes(t *testing.T) {
	tests := []struct {
		name string
		a, b *time.Time
		want int
	}{
		{name: "both missing", want: 0},
		{name: "the first missing goes last", b: at(1), want: 1},
		{name: "the second missing goes last", a: at(1), want: -1},
		{name: "the earlier goes first", a: at(1), b: at(2), want: -1},
		{name: "the later goes last", a: at(2), b: at(1), want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := compareTimes(tt.a, tt.b)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStartMode(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*Workflow)
		node  Node
		want  service.StartMode
	}{
		{name: "a pod", node: pod("p", "build", "Running"), want: service.StartAuto},
		{name: "a suspend with no duration", setup: func(w *Workflow) { w.Spec.Templates = []Template{{Name: "approve", Suspend: &Suspend{}}} }, node: Node{Type: nodeSuspend, TemplateName: "approve"}, want: service.StartManual},
		{name: "a suspend with a duration", setup: func(w *Workflow) { w.Spec.Templates = []Template{{Name: "pause", Suspend: &Suspend{Duration: "1m"}}} }, node: Node{Type: nodeSuspend, TemplateName: "pause"}, want: service.StartAuto},
		{
			name: "a suspend stored from the workflow template",
			setup: func(w *Workflow) {
				w.Status.StoredTemplates = map[string]Template{"namespaced/ci/approve": {Name: "approve", Suspend: &Suspend{}}}
			},
			node: Node{Type: nodeSuspend, TemplateRef: &TemplateRef{Name: "ci", Template: "approve"}},
			want: service.StartManual,
		},
		{name: "a suspend whose template is not found", node: Node{Type: nodeSuspend, TemplateName: "gone"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w := wf("Running")
			if tt.setup != nil {
				tt.setup(w)
			}

			// Act
			got := startMode(w, tt.node)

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
			err := e.Require()

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestSourceLog(t *testing.T) {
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
		{name: "the last attempt of a step with retries", key: "r", setup: logOf(podName(wf(""), pod("r1", "deploy(1)", ""))), want: "built ok\n"},
		{name: "a step with no pod", key: "a", setup: func(*MockBasedClient) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, c := newWorkflowEngine(t)
			w := wf("Running", pod("b", "build", "Succeeded"), retry, pod("r0", "deploy(0)", "Failed"), pod("r1", "deploy(1)", "Failed"), Node{ID: "a", Type: nodeSuspend})
			c.On("Workflow", mock.Anything, testWorkflow).Return(w, nil)
			tt.setup(c)
			var got bytes.Buffer

			// Act
			err := source{e}.Log(t.Context(), testWorkflow, expect.Job{Key: tt.key}, &got)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.String())
		})
	}
}

func TestSourceFailsToRead(t *testing.T) {
	tests := []struct {
		name string
		read func(context.Context, source) error
	}{
		{"the run", func(ctx context.Context, s source) error { _, err := s.Run(ctx, testWorkflow); return err }},
		{"the jobs", func(ctx context.Context, s source) error { _, err := s.Jobs(ctx, testWorkflow, true); return err }},
		{"a log", func(ctx context.Context, s source) error {
			return s.Log(ctx, testWorkflow, expect.Job{Key: "b"}, io.Discard)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, c := newWorkflowEngine(t)
			c.On("Workflow", mock.Anything, testWorkflow).Return(nil, errBoom)

			// Act
			err := tt.read(t.Context(), source{e})

			// Assert
			require.ErrorIs(t, err, errBoom)
		})
	}
}

func TestEngineJobLogShouldContain(t *testing.T) {
	inBubble(t, func(t *testing.T, ctx context.Context) {
		// Arrange
		e, c := newWorkflowEngine(t)
		c.On("Workflow", mock.Anything, testWorkflow).Return(wf("Succeeded", pod("b", "build", "Succeeded")), nil)
		c.On("Log", mock.Anything, testWorkflow, "ci-x7k2p-build-1696979478", mock.Anything).Return("built 1.2.0\n", nil)

		// Act
		err := e.JobLogShouldContain(ctx, "build", "1.2.0")

		// Assert
		require.NoError(t, err)
	})
}
