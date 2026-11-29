package argo

import (
	"strings"
	"testing"
	"time"

	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/expect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
		{name: "an unknown phase", wf: wf("Unknown"), wantErr: errNoEquivalentStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w := tt.wf

			// Act
			got := w.toRun()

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
	got := w.toRun()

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
	got := w.toJobs()

	// Assert
	assert.Equal(t, []expect.Job{
		{Key: "b", Name: "build", Status: service.StatusSucceeded, Start: service.StartAuto, StartedAt: at(0), FinishedAt: at(3), Duration: 3 * time.Minute},
		{Key: "a", Name: "approve", Status: service.StatusWaiting, Start: service.StartManual, StartedAt: at(2)},
		{Key: "t", Name: "test", Status: service.StatusRunning, Start: service.StartAuto, StartedAt: at(4)},
		{Key: "r", Name: "deploy", Status: service.StatusFailed, Start: service.StartAuto, StartedAt: at(5), FinishedAt: at(9), Duration: 4 * time.Minute},
		{Key: "l", Name: "lint", Status: service.StatusPending, Start: service.StartAuto},
	}, got, "steps in the order they started, the not started last; no structure, no attempts")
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
			got := w.startMode(tt.node)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPodName(t *testing.T) {
	long := strings.Repeat("t", 300)
	tests := []struct {
		name   string
		format string
		node   Node
		want   string
	}{
		{name: "v2, a step", node: Node{ID: "ci-x7k2p-1", Name: "ci-x7k2p.build", TemplateName: "build"}, want: "ci-x7k2p-build-1696979478"},
		{name: "v2, a step from a template ref", node: Node{Name: "ci-x7k2p.build", TemplateRef: &TemplateRef{Name: "lib", Template: "compile"}}, want: "ci-x7k2p-compile-1696979478"},
		{name: "v2, an inline template", node: Node{Name: "ci-x7k2p.approve.inline", TemplateName: "x"}, want: "ci-x7k2p-3962405394"},
		{name: "v2, the workflow's own pod", node: Node{Name: "ci-x7k2p"}, want: "ci-x7k2p"},
		{name: "v2, a long prefix", node: Node{Name: "ci-x7k2p.build", TemplateName: long}, want: ("ci-x7k2p-" + long)[:maxPodNamePrefix] + "-1696979478"},
		{name: "v1", format: "v1", node: Node{ID: "ci-x7k2p-1234", Name: "ci-x7k2p.build", TemplateName: "build"}, want: "ci-x7k2p-1234"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w := wf("Running")
			if tt.format != "" {
				w.Metadata.Annotations = map[string]string{annotationPodNameFormat: tt.format}
			}

			// Act
			got := w.podName(tt.node)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
