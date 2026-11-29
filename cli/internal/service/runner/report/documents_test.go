package report

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// foldOf is the run events tell.
func foldOf(events []service.Event) *service.RunState {
	var s service.RunState
	for _, e := range events {
		s.Apply(e)
	}
	return &s
}

// scenarioOf is the scenario of s with id.
func scenarioOf(t *testing.T, s *service.RunState, id string) *service.ScenarioState {
	t.Helper()
	for sc := range s.Scenarios() {
		if sc.Scenario.Id == id {
			return sc
		}
	}
	require.Failf(t, "no scenario", "id %s", id)
	return nil
}

// reportSettingsOf is the settings NewWriter gives reportConfig's run.
func reportSettingsOf(t *testing.T) reportSettings {
	t.Helper()
	w, err := NewWriter(t.TempDir(), nil, reportPlugins, reportBuildInfo, reportConfig())
	require.NoError(t, err)
	return w.settings
}

func mustEncodeYAML(t *testing.T, v any) string {
	t.Helper()
	content, err := (&Writer{}).encodeYAML(v)
	require.NoError(t, err)
	return string(content)
}

// reportRunEvents are the events of whole runs of the three scenarios, by how they end.
func (r reportRun) reportRunEvents() map[string][]service.Event {
	sec := time.Second
	deploy := r.deployEvents()
	healthPassed := slices.Concat(
		[]service.Event{service.ScenarioStartedEvent{Scenario: r.health, TraceID: reportTraceID, At: reportAt(2 * sec)}},
		step(r.health, 0, 2*sec, sec, service.StepStatusPassed, nil),
		step(r.health, 1, 3*sec, sec, service.StepStatusPassed, nil),
		[]service.Event{finished(r.health, 5*sec, service.ScenarioResult{Outcome: service.OutcomePassed, Step: 2, StepStatus: service.StepStatusPassed, Duration: 3 * sec})},
	)
	noSteps := finished(r.stepless, 0, service.ScenarioResult{
		Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonNoSteps, Err: fmt.Errorf("%w: %q", errNoSteps, "Has no steps"),
	})
	drained := service.ScenarioResult{Outcome: service.OutcomeSkipped, Reason: service.OutcomeReasonDrained, Err: errDrained}
	return map[string][]service.Event{
		"started": {r.started()},
		"running": slices.Concat([]service.Event{r.started(), service.ScenarioStartedEvent{Scenario: r.deploy, TraceID: reportTraceID, At: reportAt(sec)}},
			passedSteps(r.deploy, 0, 2),
			[]service.Event{service.StepStartedEvent{Scenario: r.deploy, Index: 2, SpanID: reportSpanID(2), At: reportAt(5 * sec)}},
			healthPassed),
		"failed": slices.Concat(deploy["failed"], healthPassed, []service.Event{noSteps, service.RunFinishedEvent{At: reportAt(14 * sec)}}),
		"drained": slices.Concat([]service.Event{r.started()}, healthPassed, []service.Event{
			service.RunDrainingEvent{At: reportAt(10 * sec)},
			finished(r.deploy, 10*sec, drained), finished(r.stepless, 10*sec, drained),
			service.RunFinishedEvent{At: reportAt(10 * sec)},
		}),
		"cancelled": slices.Concat(deploy["cancelled"], healthPassed, []service.Event{
			finished(r.stepless, 7*sec, service.ScenarioResult{Outcome: service.OutcomeCancelled, Err: context.Canceled}),
			service.RunFinishedEvent{Err: context.Canceled, At: reportAt(8 * sec)},
		}),
		"errored": slices.Concat([]service.Event{r.started()}, healthPassed, []service.Event{service.RunFinishedEvent{Err: errSuite, At: reportAt(12 * sec)}}),
	}
}

func TestExecutionReport(t *testing.T) {
	r := newReportRun(t)
	runs := r.reportRunEvents()
	settings := reportSettingsOf(t)
	tests := []struct {
		name   string
		events []service.Event
		golden string
	}{
		{name: "started: every scenario waits", events: runs["started"], golden: "execution_started.yaml"},
		{name: "running", events: runs["running"], golden: "execution_running.yaml"},
		{name: "failed", events: runs["failed"], golden: "execution_failed.yaml"},
		{name: "drained", events: runs["drained"], golden: "execution_drained.yaml"},
		{name: "cancelled", events: runs["cancelled"], golden: "execution_cancelled.yaml"},
		{name: "errored: the run's error", events: runs["errored"], golden: "execution_errored.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			state := foldOf(tt.events)

			// Act
			got := mustEncodeYAML(t, (&Writer{}).executionReportOf(state, settings))

			// Assert
			assert.Equal(t, readGolden(t, tt.golden), got)
			assertNoSecret(t, got)
		})
	}
}

func TestExecutionReportFailed(t *testing.T) {
	// Arrange
	r := newReportRun(t)
	state := foldOf(r.reportRunEvents()["failed"])

	// Act
	got := mustEncodeYAML(t, (&Writer{}).executionReportOf(state, reportSettingsOf(t)))

	// Assert
	lines := strings.Split(got, "\n")
	assert.Equal(t, []string{
		"apiVersion: sauron.raitonbl.github.io/v1",
		"kind: ExecutionReport",
		"id: " + reportRunID,
		"name: Release check",
		"state: FAILED",
		"scenarioCount: {WAITING: 0, RUNNING: 0, PASSED: 1, FAILED: 1, ERRORED: 1, SKIPPED: 0, CANCELLED: 0}",
	}, lines[:6])
	var failed []string
	for _, line := range lines {
		if strings.Contains(line, "state: FAILED") && strings.HasPrefix(strings.TrimSpace(line), "- {") {
			failed = append(failed, line)
		}
	}
	require.Len(t, failed, 1, "each scenario is one physical line")
	for _, want := range []string{
		"id: " + reportDeployScenario, "line: 7", "failedStep: 4", "name: Deploys on tag",
		"directory: deploy/Deploys-on-tag", "executionGroup: db", "error: 'gitlab: pipeline 123: failed'",
	} {
		assert.Contains(t, failed[0], want)
	}
	assert.NotContains(t, got, "job deploy: exit 1")
	assert.Equal(t, 1, strings.Count(got, "path: deploy.feature\n"))
	var top []string
	for _, line := range lines {
		if line != "" && line[0] != ' ' && line[0] != '-' {
			top = append(top, strings.SplitN(line, ":", 2)[0])
		}
	}
	assert.Equal(t, "configuration", top[len(top)-1])
	settingsPart, _, _ := strings.Cut(got, "\nconfiguration:")
	// The configuration's empty values are left out once Configuration.Public() prunes them.
	assert.NotRegexp(t, regexp.MustCompile(`(?m)(: ""|: \[\]|: \{\})$`), settingsPart)
	assert.NotContains(t, got, "drained:")
	stepless := indexLineOf(t, got, reportStepless)
	assert.Contains(t, stepless, "state: ERRORED, reason: NO-STEPS")
	assert.NotContains(t, stepless, "failedStep")
	assert.Contains(t, got, "parameters: {"+reportParameterName+": "+reportParameterValue+"}")
	assertNoSecret(t, got)
}

func TestExecutionReportStarted(t *testing.T) {
	// Arrange
	r := newReportRun(t)
	state := foldOf(r.reportRunEvents()["started"])

	// Act
	got := mustEncodeYAML(t, (&Writer{}).executionReportOf(state, reportSettingsOf(t)))

	// Assert
	for _, key := range []string{"completionDate:", "drainDate:", "error:"} {
		assert.NotContains(t, got, key)
	}
	for _, id := range []string{reportDeployScenario, reportHealthScenario, reportStepless} {
		assert.Contains(t, indexLineOf(t, got, id), "state: WAITING")
	}
}

func TestIndexErrorOf(t *testing.T) {
	failedAt := func(stepErr, err error) *service.ScenarioState {
		sc := &service.ScenarioState{State: service.StateFailed, FailedStep: -1, Err: err, Steps: []service.StepState{{Index: 0}}}
		if stepErr != nil {
			sc.FailedStep, sc.Steps[0].Err = 0, stepErr
		}
		return sc
	}
	tests := []struct {
		name   string
		sc     *service.ScenarioState
		want   string
		assert func(t *testing.T, got string)
	}{
		{name: "first line only", sc: failedAt(nil, errPipeline), want: "gitlab: pipeline 123: failed"},
		{
			name: "cut at 300 bytes", sc: failedAt(nil, errors.New(strings.Repeat("a", 400))),
			assert: func(t *testing.T, got string) { assert.Len(t, got, 300) },
		},
		{
			name: "cut on a rune", sc: failedAt(nil, errors.New(strings.Repeat("a", 299)+strings.Repeat("é", 10))),
			assert: func(t *testing.T, got string) {
				assert.LessOrEqual(t, len(got), 300)
				assert.True(t, utf8.ValidString(got))
			},
		},
		{name: "the step's error wins over the scenario's", sc: failedAt(errPipeline, errUndo), want: "gitlab: pipeline 123: failed"},
		{name: "none", sc: failedAt(nil, nil), want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := (&Writer{}).indexErrorOf(tt.sc)

			// Assert
			if tt.assert != nil {
				tt.assert(t, got)
				return
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestIndexScenarioIsOneLine(t *testing.T) {
	// Arrange
	// Longer than a line the encoder would fold, and cut by indexErrorOf.
	first := `a: "b" #c {d}` + strings.Repeat(" wörd", 60)
	sc := &service.ScenarioState{
		State: service.StateFailed, FailedStep: -1,
		Err: errors.New(first + "\n" + strings.Repeat("é", 400)),
	}
	want := (&Writer{}).indexErrorOf(sc)
	require.Less(t, len(want), len(first))
	line := reportIndexScenario{ID: reportDeployScenario, State: sc.State, Name: "x", Error: want}

	// Act
	out := mustEncodeYAML(t, []reportIndexScenario{line})

	// Assert
	assert.Equal(t, 1, strings.Count(out, "\n"), out)
	var back []map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(out), &back))
	require.Len(t, back, 1)
	assert.Equal(t, want, back[0]["error"])
}

func TestScenarioReport(t *testing.T) {
	r := newReportRun(t)
	deploy := r.deployEvents()
	sec := time.Second
	running := slices.Concat([]service.Event{
		r.started(), service.ScenarioStartedEvent{Scenario: r.health, TraceID: reportTraceID, At: reportAt(3 * sec)},
	}, step(r.health, 0, 3*sec, 2*sec, service.StepStatusPassed, nil),
		[]service.Event{service.StepStartedEvent{Scenario: r.health, Index: 1, SpanID: reportSpanID(1), At: reportAt(5 * sec)}})
	activityChanged := func(activity service.EngineActivity) service.ScenarioEngineActivityChangedEvent {
		return service.ScenarioEngineActivityChangedEvent{Scenario: r.health, Activity: activity, At: reportAt(6 * sec)}
	}
	withoutURL := reportActivity()
	withoutURL.Workflows = append(withoutURL.Workflows[:1:1], service.WorkflowRun{ID: "1003"})
	tests := []struct {
		name   string
		events []service.Event
		id     string
		golden string
	}{
		{name: "waiting from the run's start, with every step", events: []service.Event{r.started()}, id: reportDeployScenario, golden: "scenario_waiting.yaml"},
		{name: "running: the running step has a start and no duration", events: running, id: reportHealthScenario, golden: "scenario_running.yaml"},
		{
			name: "the engine's activity; a workflow without a URL is its id", events: append(slices.Clone(running), activityChanged(withoutURL)),
			id: reportHealthScenario, golden: "scenario_activity.yaml",
		},
		{
			name: "activity with only a branch writes only the branch", events: append(slices.Clone(running), activityChanged(service.EngineActivity{Branch: "sauron/answers-on-health"})),
			id: reportHealthScenario, golden: "scenario_activity_branch_only.yaml",
		},
		{name: "failed: the error once, on its step", events: deploy["failed"], id: reportDeployScenario, golden: "scenario_failed.yaml"},
		{name: "timed out", events: deploy["timed out"], id: reportDeployScenario, golden: "scenario_timed_out.yaml"},
		{name: "skipped by a drain before it started", events: deploy["drained"], id: reportDeployScenario, golden: "scenario_drained.yaml"},
		{name: "cancelled while a step ran", events: deploy["cancelled"], id: reportDeployScenario, golden: "scenario_cancelled.yaml"},
		{name: "the setup failed: the error is the scenario's", events: deploy["setup failed"], id: reportDeployScenario, golden: "scenario_setup_failed.yaml"},
		{
			name: "no steps", id: reportStepless, golden: "scenario_no_steps.yaml",
			events: []service.Event{r.started(), finished(r.stepless, 0, service.ScenarioResult{
				Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonNoSteps, Err: fmt.Errorf("%w: %q", errNoSteps, "Has no steps"),
			})},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			state := foldOf(tt.events)

			// Act
			got := mustEncodeYAML(t, (&Writer{}).scenarioReportOf(state, scenarioOf(t, state, tt.id)))

			// Assert
			assert.Equal(t, readGolden(t, tt.golden), got)
		})
	}
}

func TestScenarioReportFailed(t *testing.T) {
	// Arrange
	r := newReportRun(t)
	state := foldOf(r.deployEvents()["failed"])

	// Act
	got := mustEncodeYAML(t, (&Writer{}).scenarioReportOf(state, scenarioOf(t, state, reportDeployScenario)))

	// Assert
	var keys []string
	for line := range strings.Lines(got) {
		if line[0] != ' ' && line[0] != '-' {
			keys = append(keys, strings.SplitN(line, ":", 2)[0])
		}
	}
	assert.Equal(t, []string{
		"apiVersion", "kind", "id", "executionId", "featureId", "name", "path", "line", "tag", "executionGroup",
		"state", "failedStep", "waitingDate", "startDate", "completionDate", "duration", "traceId", "step",
	}, keys)
	for _, want := range []string{
		"kind: ScenarioReport\n", "executionId: " + reportRunID + "\n", "featureId: " + reportDeployID + "\n",
		"path: deploy.feature\n", "line: 7\n", "tag: ['@sauron_group_db', '@slow']\n", "executionGroup: db\n",
		"state: FAILED\n", "failedStep: 4\n",
	} {
		assert.Contains(t, got, want)
	}
	var doc scenarioReport
	require.NoError(t, yaml.Unmarshal([]byte(got), &doc))
	require.Len(t, doc.Step, 6)
	failed := doc.Step[4]
	assert.Equal(t, 4, failed.Index)
	assert.Equal(t, int64(16), failed.Line)
	assert.Equal(t, "Then", failed.Keyword)
	assert.Equal(t, "the pipeline succeeds", failed.Text)
	assert.Equal(t, service.StateFailed, failed.State)
	assert.False(t, failed.StartDate.IsZero())
	assert.NotNil(t, failed.Duration)
	assert.Equal(t, "7a1f0c22d4e5b6a7", failed.SpanID)
	assert.Contains(t, got, "    error: |-\n      gitlab: pipeline 123: failed\n      job deploy: exit 1\n")
	assert.Equal(t, reportStep{Index: 5, Line: 17, Keyword: "But", Text: "no job is retried", State: service.StateSkipped}, doc.Step[5])
	assert.Equal(t, int64(4), doc.Step[0].Line, "the background's step")
}

func TestScenarioBDD(t *testing.T) {
	r := newReportRun(t)
	deploy := r.deployEvents()
	tests := []struct {
		name   string
		events []service.Event
		id     string
		golden string
	}{
		{name: "passed: every step with its keyword as written, its argument, state and time", events: deploy["passed"], id: reportDeployScenario, golden: "bdd_passed.txt"},
		{name: "failed: the error under its step, the next steps skipped", events: deploy["failed"], id: reportDeployScenario, golden: "bdd_failed.txt"},
		{name: "the cleanup failed after the last step passed", events: deploy["cleanup failed"], id: reportDeployScenario, golden: "bdd_cleanup_failed.txt"},
		{name: "the setup failed before any step", events: deploy["setup failed"], id: reportDeployScenario, golden: "bdd_setup_failed.txt"},
		{name: "an error before it started is the setup's", events: deploy["errored before it started"], id: reportDeployScenario, golden: "bdd_setup_failed_not_started.txt"},
		{
			name: "an error after a passed step before the last is not the cleanup's", events: deploy["stopped after a step passed, before the last"],
			id: reportDeployScenario, golden: "bdd_stopped_after_passed_step.txt",
		},
		{name: "skipped by a drain before it started", events: deploy["drained"], id: reportDeployScenario, golden: "bdd_drained.txt"},
		{name: "timed out", events: deploy["timed out"], id: reportDeployScenario, golden: "bdd_timed_out.txt"},
		{name: "an undefined step", events: deploy["undefined"], id: reportDeployScenario, golden: "bdd_undefined.txt"},
		{name: "cancelled while a step ran", events: deploy["cancelled"], id: reportDeployScenario, golden: "bdd_cancelled.txt"},
		{
			name: "a scenario without steps: its error is the setup's", id: reportStepless, golden: "bdd_no_steps.txt",
			events: []service.Event{r.started(), finished(r.stepless, 0, service.ScenarioResult{
				Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonNoSteps, Err: fmt.Errorf("%w: %q", errNoSteps, "Has no steps"),
			})},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			state := foldOf(tt.events)

			// Act
			got := (&Writer{}).bddOf(scenarioOf(t, state, tt.id))

			// Assert
			assert.Equal(t, readGolden(t, tt.golden), got)
		})
	}
}
