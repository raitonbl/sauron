package argo

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/expect"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/runs"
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
		{name: "running", wf: wf("Running", pod("p", "build", "Running")), want: expect.Run{Status: provider.StatusRunning}},
		{name: "waiting on a suspend step", wf: wf("Running", waiting), want: expect.Run{Status: provider.StatusWaiting}},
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
	assert.Equal(t, expect.Run{Status: provider.StatusSucceeded, Duration: 5 * time.Minute}, got)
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
		{Key: "b", Name: "build", Status: provider.StatusSucceeded, Start: provider.StartAuto, StartedAt: at(0), FinishedAt: at(3), Duration: 3 * time.Minute},
		{Key: "a", Name: "approve", Status: provider.StatusWaiting, Start: provider.StartManual, StartedAt: at(2)},
		{Key: "t", Name: "test", Status: provider.StatusRunning, Start: provider.StartAuto, StartedAt: at(4)},
		{Key: "r", Name: "deploy", Status: provider.StatusFailed, Start: provider.StartAuto, StartedAt: at(5), FinishedAt: at(9), Duration: 4 * time.Minute},
		{Key: "l", Name: "lint", Status: provider.StatusPending, Start: provider.StartAuto},
	}, got, "steps in the order they started, the not started last; no structure, no attempts")
}

func TestStartMode(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*Workflow)
		node  Node
		want  provider.StartMode
	}{
		{name: "a pod", node: pod("p", "build", "Running"), want: provider.StartAuto},
		{name: "a suspend with no duration", setup: func(w *Workflow) { w.Spec.Templates = []Template{{Name: "approve", Suspend: &Suspend{}}} }, node: Node{Type: nodeSuspend, TemplateName: "approve"}, want: provider.StartManual},
		{name: "a suspend with a duration", setup: func(w *Workflow) { w.Spec.Templates = []Template{{Name: "pause", Suspend: &Suspend{Duration: "1m"}}} }, node: Node{Type: nodeSuspend, TemplateName: "pause"}, want: provider.StartAuto},
		{
			name: "a suspend stored from the workflow template",
			setup: func(w *Workflow) {
				w.Status.StoredTemplates = map[string]Template{"namespaced/ci/approve": {Name: "approve", Suspend: &Suspend{}}}
			},
			node: Node{Type: nodeSuspend, TemplateRef: &TemplateRef{Name: "ci", Template: "approve"}},
			want: provider.StartManual,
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
		started bool
		wantErr error
	}{
		{name: "no workflow yet", wantErr: runs.ErrNoWorkflow},
		{name: "a submitted workflow", started: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, _ := newEngine(t)
			if tt.started {
				e, _ = newWorkflowEngine(t)
			}

			// Act
			err := e.Require()

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestSourceLog(t *testing.T) {
	retry := Node{ID: "r", DisplayName: "deploy", Type: nodeRetry, Children: []string{"r0", "r1"}}
	tests := []struct {
		name    string
		key     string
		wantPod string
	}{
		{name: "a step's pod", key: "b", wantPod: "ci-x7k2p-build-1696979478"},
		{name: "the last attempt of a step with retries", key: "r", wantPod: podName(wf(""), pod("r1", "deploy(1)", ""))},
		{name: "a step with no pod", key: "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, c := newWorkflowEngine(t)
			w := wf("Running", pod("b", "build", "Succeeded"), retry, pod("r0", "deploy(0)", "Failed"), pod("r1", "deploy(1)", "Failed"), Node{ID: "a", Type: nodeSuspend})
			c.On("Workflow", mock.Anything, testWorkflow).Return(w, nil)
			if tt.wantPod != "" {
				c.On("Log", mock.Anything, testWorkflow, tt.wantPod).Return("built ok\n", nil)
			}

			// Act
			got, err := source{e}.Log(t.Context(), testWorkflow, expect.Job{Key: tt.key})

			// Assert
			require.NoError(t, err)
			if tt.wantPod != "" {
				assert.Equal(t, "built ok\n", got)
			} else {
				assert.Empty(t, got)
			}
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
			_, err := s.Log(ctx, testWorkflow, expect.Job{Key: "b"})
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, c := newWorkflowEngine(t)
			c.On("Workflow", mock.Anything, testWorkflow).Return(nil, errArgo)

			// Act
			err := tt.read(t.Context(), source{e})

			// Assert
			require.ErrorIs(t, err, errArgo)
		})
	}
}

func TestEngineJobLogShouldContain(t *testing.T) {
	inBubble(t, func(t *testing.T, ctx context.Context) {
		// Arrange
		e, c := newWorkflowEngine(t)
		c.On("Workflow", mock.Anything, testWorkflow).Return(wf("Succeeded", pod("b", "build", "Succeeded")), nil)
		c.On("Log", mock.Anything, testWorkflow, "ci-x7k2p-build-1696979478").Return("built 1.2.0\n", nil)

		// Act
		err := e.JobLogShouldContain(ctx, "build", "1.2.0")

		// Assert
		require.NoError(t, err)
	})
}
