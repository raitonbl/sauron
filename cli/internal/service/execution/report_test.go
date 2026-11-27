package execution

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	gherkin "github.com/cucumber/gherkin/go/v42"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/service"
)

const (
	reportDeployFeature = `Feature: Deploy

  Background:
    Given the project "group/x"

  @sauron_group_db @slow
  Scenario: Deploys on tag
    * a tag is pushed
    And the tag is signed by:
      | key  | value   |
      | algo | ed25519 |
    When the pipeline runs with:
      """
      stages: all
      """
    Then the pipeline succeeds
    But no job is retried
`
	reportSmokeFeature = `Feature: Smoke

  Scenario: Answers on /health
    Given the service is up
    Then the health endpoint answers

  Scenario: Has no steps
`
	reportTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	// The configuration's secrets, and a parameter: none may reach a report file.
	reportToken          = "glpat-s3cr3t-token"
	reportPluginPassword = "plugin-s3cr3t"
	reportParameterName  = "release_token"
	reportParameterValue = "p4ram-value"
)

var (
	reportBuild = config.BuildInfo{Name: "sauron", Version: "1.4.0", Hash: "abc1234"}
	reportEpoch = time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)

	errPipeline      = errors.New("gitlab: pipeline 123: failed\njob deploy: exit 1")
	errUndo          = errors.New("undo: delete branch release/1: 403")
	errFolder        = errors.New("setup: scenario folder: disk full")
	errUndefinedStep = fmt.Errorf("%w: %q", service.ErrNotImplemented, `the project "group/x"`)
	errSuite         = errors.New("execution: suite db: boom")
)

func reportConfig() config.Configuration {
	return config.Configuration{
		Repository: config.Repository{Kind: "gitlab", URL: "https://gitlab.local", Token: reportToken},
		Engines:    map[string]config.Engine{"ci": {Ref: "repository", Default: true}},
		Execution:  config.Execution{Concurrency: 2, ScenarioTimeout: 30 * time.Minute},
		Parameters: map[string]string{reportParameterName: reportParameterValue},
		Plugins:    map[string]config.Plugin{"acme": {File: "/opt/sauron/acme", Settings: map[string]any{"password": reportPluginPassword}}},
	}
}

// reportFeature parses content as the feature file at path, as service/discovery does: each
// scenario in the group of its group tag, each step with its keyword as written.
func reportFeature(t *testing.T, path, content string) service.Feature {
	t.Helper()
	var next int
	newID := func() string {
		next++
		return strconv.Itoa(next)
	}
	doc, err := gherkin.ParseGherkinDocument(strings.NewReader(content), newID)
	require.NoError(t, err)
	written := map[string]string{}
	for _, child := range doc.Feature.Children {
		var steps []*messages.Step
		switch {
		case child.Background != nil:
			steps = child.Background.Steps
		case child.Scenario != nil:
			steps = child.Scenario.Steps
		}
		for _, s := range steps {
			written[s.Id] = strings.TrimSpace(s.Keyword)
		}
	}
	feature := service.Feature{
		Source: service.Source{Path: path}, Contents: []byte(content), Pickles: gherkin.Pickles(*doc, path, newID),
		Groups: map[string]string{}, Keywords: map[string]string{},
	}
	for _, p := range feature.Pickles {
		for _, tag := range p.Tags {
			if g, ok := strings.CutPrefix(tag.Name, service.GroupTagPrefix); ok {
				feature.Groups[p.Id] = g
			}
		}
		for _, s := range p.Steps {
			feature.Keywords[s.Id] = written[s.AstNodeIds[0]]
		}
	}
	return feature
}

// reparsed is s as the suite runner reports it: godog parses the file again, so its pickle
// and step ids differ from the plan's, while its file, line and steps are the same.
func reparsed(s service.Scenario) service.Scenario {
	p := *s.Pickle
	p.Id = "godog-" + p.Id
	p.Steps = make([]*messages.PickleStep, len(s.Steps))
	for i, step := range s.Steps {
		clone := *step
		clone.Id = "godog-" + step.Id
		p.Steps[i] = &clone
	}
	return service.Scenario{Source: s.Source, Pickle: &p}
}

func reportAt(d time.Duration) time.Time { return reportEpoch.Add(d) }

// reportFacts are facts with every key: a merge request whose event came at 12:00:04 in UTC+2,
// and two runs.
func reportFacts() service.ScenarioFacts {
	return service.ScenarioFacts{
		Branch:          "sauron/answers-on-health",
		Commit:          "9fceb02d0ae598e95dc970b74767f19372d61af8",
		MergeRequestID:  42,
		MergeRequestURL: "https://gitlab.local/group/x/-/merge_requests/42",
		GitEvent:        "merge_request",
		GitEventAt:      reportAt(4 * time.Second).In(time.FixedZone("UTC+2", 2*60*60)),
		Workflows: []service.WorkflowRun{
			{ID: "1001", URL: "https://gitlab.local/group/x/-/pipelines/1001"},
			{ID: "1002", URL: "https://gitlab.local/group/x/-/pipelines/1002"},
		},
	}
}

// reportRun is the features of the report tests, by path, and their scenarios as the suite
// runner reports them.
type reportRun struct {
	features                 []service.Feature
	deploy, health, stepless service.Scenario
}

func newReportRun(t *testing.T) reportRun {
	t.Helper()
	deploy := reportFeature(t, "deploy.feature", reportDeployFeature)
	smoke := reportFeature(t, "smoke.feature", reportSmokeFeature)
	return reportRun{
		features: []service.Feature{deploy, smoke},
		deploy:   reparsed(service.Scenario{Source: deploy.Source, Pickle: deploy.Pickles[0]}),
		health:   reparsed(service.Scenario{Source: smoke.Source, Pickle: smoke.Pickles[0]}),
		stepless: reparsed(service.Scenario{Source: smoke.Source, Pickle: smoke.Pickles[1]}),
	}
}

func (r reportRun) started() service.RunStarted {
	var planned []service.PlannedScenario
	for _, f := range r.features {
		for _, p := range f.Pickles {
			planned = append(planned, service.PlannedScenario{Scenario: service.Scenario{Source: f.Source, Pickle: p}, Group: f.GroupOf(p)})
		}
	}
	return service.RunStarted{RunID: "run-1", At: reportEpoch, Scenarios: planned}
}

// step is the StepStarted of s's step index at start, and its StepFinished took later.
func step(s service.Scenario, index int, start, took time.Duration, status service.StepStatus, err error) []service.Event {
	return []service.Event{
		service.StepStarted{Scenario: s, Index: index, At: reportAt(start)},
		service.StepFinished{Scenario: s, Index: index, Status: status, Err: err, At: reportAt(start + took)},
	}
}

// passedSteps are s's steps from first to before last, started from 1s on every 2s, each
// passing in 1s.
func passedSteps(s service.Scenario, first, last int) []service.Event {
	var events []service.Event
	for i := first; i < last; i++ {
		events = append(events, step(s, i, time.Duration(1+2*i)*time.Second, time.Second, service.StepStatusPassed, nil)...)
	}
	return events
}

func finished(s service.Scenario, at time.Duration, result service.ScenarioResult) service.ScenarioFinished {
	result.Scenario = s
	return service.ScenarioFinished{Result: result, At: reportAt(at)}
}

// deployEvents are the events of the deploy scenario for each way it ends, from RunStarted on.
func (r reportRun) deployEvents() map[string][]service.Event {
	s, sec := r.deploy, time.Second
	started := service.ScenarioStarted{Scenario: s, TraceID: reportTraceID, At: reportAt(sec)}
	allPassed := passedSteps(s, 0, 6)
	return map[string][]service.Event{
		"passed": slices.Concat([]service.Event{r.started(), started}, allPassed, []service.Event{
			finished(s, 13*sec, service.ScenarioResult{Outcome: service.OutcomePassed, Step: 6, StepStatus: service.StepStatusPassed, Duration: 12 * sec}),
		}),
		"failed": slices.Concat([]service.Event{r.started(), started}, passedSteps(s, 0, 4),
			step(s, 4, 9*sec, sec, service.StepStatusFailed, errPipeline),
			step(s, 5, 10*sec, 0, service.StepStatusSkipped, nil),
			[]service.Event{finished(s, 13*sec, service.ScenarioResult{Outcome: service.OutcomeFailed, Step: 5, StepStatus: service.StepStatusFailed, Duration: 12 * sec, Err: errPipeline})},
		),
		"cleanup failed": slices.Concat([]service.Event{r.started(), started}, allPassed, []service.Event{
			finished(s, 13*sec, service.ScenarioResult{Outcome: service.OutcomeFailed, Step: 6, StepStatus: service.StepStatusPassed, Duration: 12 * sec, Err: errUndo}),
		}),
		"setup failed": slices.Concat([]service.Event{r.started(), started},
			step(s, 0, sec, 0, service.StepStatusSkipped, nil), step(s, 1, sec, 0, service.StepStatusSkipped, nil),
			step(s, 2, sec, 0, service.StepStatusSkipped, nil), step(s, 3, sec, 0, service.StepStatusSkipped, nil),
			step(s, 4, sec, 0, service.StepStatusSkipped, nil), step(s, 5, sec, 0, service.StepStatusSkipped, nil),
			[]service.Event{finished(s, 2*sec, service.ScenarioResult{Outcome: service.OutcomeErrored, Duration: sec, Err: errFolder})},
		),
		"errored before it started": {r.started(),
			finished(s, 0, service.ScenarioResult{Outcome: service.OutcomeErrored, Err: errFolder}),
		},
		"stopped after a step passed, before the last": slices.Concat([]service.Event{r.started(), started}, passedSteps(s, 0, 3), []service.Event{
			finished(s, 7*sec, service.ScenarioResult{Outcome: service.OutcomeFailed, Step: 3, StepStatus: service.StepStatusPassed, Duration: 6 * sec, Err: errUndo}),
		}),
		"drained": {r.started(), service.RunDraining{At: reportAt(10 * sec)},
			finished(s, 10*sec, service.ScenarioResult{Outcome: service.OutcomeSkipped, Reason: service.OutcomeReasonDrained, Err: errDrained}),
		},
		"timed out": slices.Concat([]service.Event{r.started(), started}, passedSteps(s, 0, 3),
			step(s, 3, 7*sec, 29*time.Minute+54*sec, service.StepStatusFailed, context.DeadlineExceeded),
			step(s, 4, 30*time.Minute+sec, 0, service.StepStatusSkipped, nil),
			step(s, 5, 30*time.Minute+sec, 0, service.StepStatusSkipped, nil),
			[]service.Event{finished(s, 30*time.Minute+2*sec, service.ScenarioResult{
				Outcome: service.OutcomeFailed, Reason: service.OutcomeReasonTimedOut, Step: 4, StepStatus: service.StepStatusFailed,
				Duration: 30*time.Minute + sec, Err: context.DeadlineExceeded,
			})},
		),
		"undefined": slices.Concat([]service.Event{r.started(), started},
			step(s, 0, sec, 0, service.StepStatusUndefined, errUndefinedStep),
			step(s, 1, sec, 0, service.StepStatusSkipped, nil), step(s, 2, sec, 0, service.StepStatusSkipped, nil),
			step(s, 3, sec, 0, service.StepStatusSkipped, nil), step(s, 4, sec, 0, service.StepStatusSkipped, nil),
			step(s, 5, sec, 0, service.StepStatusSkipped, nil),
			[]service.Event{finished(s, 2*sec, service.ScenarioResult{
				Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonUndefined, Step: 1, StepStatus: service.StepStatusUndefined,
				Duration: sec, Err: errUndefinedStep,
			})},
		),
	}
}

// writeReport notifies a report writer of the run at dir of events, after making the folder
// mkdir in it, and closes it.
func writeReport(t *testing.T, dir, mkdir string, features []service.Feature, events []service.Event, router telemetryFileRouter) error {
	t.Helper()
	w, err := newReportDirectoryWriter(dir, plannedOf(features), reportBuild, reportConfig(), router)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.FromSlash(mkdir)), 0o755))
	for _, e := range events {
		w.Notify(e)
	}
	return w.Close()
}

// acceptingRouter opens and closes every trace's files it is asked to.
func acceptingRouter() *MockBasedTelemetryFileRouter {
	router := &MockBasedTelemetryFileRouter{}
	router.On("Open", mock.Anything, mock.Anything).Return(nil).Maybe()
	router.On("Close", mock.Anything).Return(nil).Maybe()
	return router
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

func readGolden(t *testing.T, name string) string {
	t.Helper()
	return readFile(t, filepath.Join("testdata", "report", name))
}

// readTree is every file under dir, concatenated.
func readTree(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	require.NoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b.WriteString(readFile(t, path))
		return nil
	}))
	return b.String()
}

func assertNoSecret(t *testing.T, content string) {
	t.Helper()
	for _, secret := range []string{reportToken, reportPluginPassword, reportParameterName, reportParameterValue} {
		assert.NotContains(t, content, secret)
	}
}

func TestScenarioBDDWriter(t *testing.T) {
	r := newReportRun(t)
	deploy := r.deployEvents()
	tests := []struct {
		name    string
		events  []service.Event
		file    string
		golden  string
		mkdir   string
		wantErr error
		wantMsg string
	}{
		{name: "passed: every step with its keyword as written, its argument, status and time", events: deploy["passed"], file: "deploy/Deploys-on-tag/bdd.txt", golden: "bdd_passed.txt"},
		{name: "failed: the error under its step, the next steps skipped", events: deploy["failed"], file: "deploy/Deploys-on-tag/bdd.txt", golden: "bdd_failed.txt"},
		{name: "the cleanup failed after the last step passed", events: deploy["cleanup failed"], file: "deploy/Deploys-on-tag/bdd.txt", golden: "bdd_cleanup_failed.txt"},
		{name: "the setup failed before any step", events: deploy["setup failed"], file: "deploy/Deploys-on-tag/bdd.txt", golden: "bdd_setup_failed.txt"},
		{name: "an error before it started is the setup's", events: deploy["errored before it started"], file: "deploy/Deploys-on-tag/bdd.txt", golden: "bdd_setup_failed_not_started.txt"},
		{
			name: "an error after a passed step before the last is not the cleanup's", events: deploy["stopped after a step passed, before the last"],
			file: "deploy/Deploys-on-tag/bdd.txt", golden: "bdd_stopped_after_passed_step.txt",
		},
		{name: "skipped by a drain before it started", events: deploy["drained"], file: "deploy/Deploys-on-tag/bdd.txt", golden: "bdd_drained.txt"},
		{name: "timed out", events: deploy["timed out"], file: "deploy/Deploys-on-tag/bdd.txt", golden: "bdd_timed_out.txt"},
		{name: "an undefined step", events: deploy["undefined"], file: "deploy/Deploys-on-tag/bdd.txt", golden: "bdd_undefined.txt"},
		{
			name: "a scenario without steps: its error is the setup's",
			events: []service.Event{r.started(), finished(r.stepless, 0, service.ScenarioResult{
				Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonNoSteps, Err: fmt.Errorf("%w: %q", errNoSteps, "Has no steps"),
			})},
			file: "smoke/Has-no-steps/bdd.txt", golden: "bdd_no_steps.txt",
		},
		{
			name: "a bdd.txt that cannot be written fails the report", events: deploy["passed"], mkdir: "deploy/Deploys-on-tag/bdd.txt",
			wantErr: syscall.EISDIR, wantMsg: "bdd.txt",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := filepath.Join(t.TempDir(), "out")

			// Act
			err := writeReport(t, dir, tt.mkdir, r.features, tt.events, acceptingRouter())

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, readGolden(t, tt.golden), readFile(t, filepath.Join(dir, filepath.FromSlash(tt.file))))
		})
	}
}

func TestScenarioOverviewWriter(t *testing.T) {
	r := newReportRun(t)
	deploy := r.deployEvents()
	sec := time.Second
	// running is the health scenario running its second step, the first passed: its overview is
	// scenario_overview_running.yaml, as a StepStarted writes nothing.
	running := slices.Concat([]service.Event{
		r.started(),
		service.ScenarioWaiting{Scenario: r.health, At: reportAt(sec)},
		service.ScenarioStarted{Scenario: r.health, TraceID: reportTraceID, At: reportAt(3 * sec)},
	}, step(r.health, 0, 3*sec, 2*sec, service.StepStatusPassed, nil),
		[]service.Event{service.StepStarted{Scenario: r.health, Index: 1, At: reportAt(5 * sec)}})
	factsChanged := func(s service.Scenario, facts service.ScenarioFacts) service.ScenarioFactsChanged {
		return service.ScenarioFactsChanged{Scenario: s, Facts: facts, At: reportAt(6 * sec)}
	}
	outsider := service.Scenario{Source: service.Source{Path: "other.feature"}, Pickle: r.health.Pickle}
	tests := []struct {
		name    string
		events  []service.Event
		file    string
		golden  string
		mkdir   string
		wantErr error
		wantMsg string
	}{
		{name: "pending from the run's start, with every step", events: []service.Event{r.started()}, file: "deploy/Deploys-on-tag/overview.yaml", golden: "scenario_overview_pending.yaml"},
		{
			name:   "the engine's facts, on disk once they changed, before the step ends",
			events: append(slices.Clone(running), factsChanged(r.health, reportFacts())),
			file:   "smoke/Answers-on-health/overview.yaml", golden: "scenario_overview_facts.yaml",
		},
		{
			name: "facts that changed again replace those written",
			events: append(slices.Clone(running),
				factsChanged(r.health, service.ScenarioFacts{
					Branch: "sauron/old", MergeRequestID: 7, MergeRequestURL: "https://gitlab.local/group/x/-/merge_requests/7",
					Workflows: []service.WorkflowRun{{ID: "900", URL: "https://gitlab.local/group/x/-/pipelines/900"}},
				}),
				factsChanged(r.health, reportFacts())),
			file: "smoke/Answers-on-health/overview.yaml", golden: "scenario_overview_facts.yaml",
		},
		{
			name:   "facts with only a branch write only the branch",
			events: append(slices.Clone(running), factsChanged(r.health, service.ScenarioFacts{Branch: "sauron/answers-on-health"})),
			file:   "smoke/Answers-on-health/overview.yaml", golden: "scenario_overview_facts_branch_only.yaml",
		},
		{
			name:   "facts of a scenario outside the plan change no file",
			events: append(slices.Clone(running), factsChanged(outsider, reportFacts())),
			file:   "smoke/Answers-on-health/overview.yaml", golden: "scenario_overview_running.yaml",
		},
		{
			name: "running: its wait, its start, its trace and the steps that ran",
			events: slices.Concat([]service.Event{
				r.started(),
				service.ScenarioWaiting{Scenario: r.health, At: reportAt(sec)},
				service.ScenarioStarted{Scenario: r.health, TraceID: reportTraceID, At: reportAt(3 * sec)},
			}, step(r.health, 0, 3*sec, 2*sec, service.StepStatusPassed, nil)),
			file: "smoke/Answers-on-health/overview.yaml", golden: "scenario_overview_running.yaml",
		},
		{name: "failed: its outcome, error, times and steps", events: deploy["failed"], file: "deploy/Deploys-on-tag/overview.yaml", golden: "scenario_overview_failed.yaml"},
		{name: "skipped by a drain before it started", events: deploy["drained"], file: "deploy/Deploys-on-tag/overview.yaml", golden: "scenario_overview_drained.yaml"},
		{name: "timed out", events: deploy["timed out"], file: "deploy/Deploys-on-tag/overview.yaml", golden: "scenario_overview_timed_out.yaml"},
		{
			name: "an overview that cannot be written fails the report", events: deploy["passed"], mkdir: "deploy/Deploys-on-tag/overview.yaml",
			wantErr: syscall.EISDIR, wantMsg: "overview.yaml",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := filepath.Join(t.TempDir(), "out")

			// Act
			err := writeReport(t, dir, tt.mkdir, r.features, tt.events, acceptingRouter())

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, readGolden(t, tt.golden), readFile(t, filepath.Join(dir, filepath.FromSlash(tt.file))))
		})
	}
}

func TestRunOverviewWriter(t *testing.T) {
	r := newReportRun(t)
	sec := time.Second
	passed := service.ScenarioResult{Outcome: service.OutcomePassed, Duration: 9 * sec}
	drained := service.ScenarioResult{Outcome: service.OutcomeSkipped, Reason: service.OutcomeReasonDrained, Err: errDrained}
	tests := []struct {
		name    string
		events  []service.Event
		golden  string
		mkdir   string
		wantErr error
		wantMsg string
	}{
		{name: "running from the run's start, with every scenario", events: []service.Event{r.started()}, golden: "run_overview_started.yaml"},
		{
			name: "running until the run finished, counting the scenarios that did",
			events: []service.Event{
				r.started(),
				finished(r.stepless, 0, service.ScenarioResult{Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonNoSteps, Err: errNoSteps}),
				finished(r.health, 10*sec, passed),
			},
			golden: "run_overview_running.yaml",
		},
		{
			name: "finished: its verdict",
			events: []service.Event{
				r.started(), finished(r.stepless, 0, passed), finished(r.health, 10*sec, passed), finished(r.deploy, 30*sec, passed),
				service.RunFinished{At: reportAt(40 * sec)},
			},
			golden: "run_overview_finished.yaml",
		},
		{
			name: "a drained run records the drain",
			events: []service.Event{
				r.started(), finished(r.health, 9*sec, passed), service.RunDraining{At: reportAt(10 * sec)},
				finished(r.deploy, 10*sec, drained), finished(r.stepless, 10*sec, drained), service.RunFinished{At: reportAt(10 * sec)},
			},
			golden: "run_overview_drained.yaml",
		},
		{
			name:   "a failed run records its error",
			events: []service.Event{r.started(), finished(r.health, 9*sec, passed), service.RunFinished{Err: errSuite, At: reportAt(12 * sec)}},
			golden: "run_overview_failed.yaml",
		},
		{
			name: "an overview that cannot be written fails the report", events: []service.Event{r.started()}, mkdir: "overview.yaml",
			wantErr: syscall.EISDIR, wantMsg: "overview.yaml",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := filepath.Join(t.TempDir(), "out")

			// Act
			err := writeReport(t, dir, tt.mkdir, r.features, tt.events, acceptingRouter())

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			got := readFile(t, filepath.Join(dir, "overview.yaml"))
			assert.Equal(t, readGolden(t, tt.golden), got)
			assertNoSecret(t, readTree(t, dir))
		})
	}
}

// newReportService is the execution service on runner, with reportConfig's secrets.
func newReportService(runner suiteRunner) service.ExecutionService {
	discovery, parser := realDiscovery()
	return &executionService{parser: parser, discovery: discovery, runner: runner, cfg: reportConfig(), mask: config.NewSecretMask(reportConfig()), router: acceptingRouter()}
}

// finishAfter runs before, then tells the suite's monitor that each of its scenarios
// finished as result says.
func finishAfter(before func(), result service.ScenarioResult) func(mock.Arguments) {
	return func(args mock.Arguments) {
		before()
		s := args.Get(1).(suite)
		for _, f := range s.Features {
			for _, p := range f.Pickles {
				result.Scenario = service.Scenario{Source: f.Source, Pickle: p}
				s.Monitor.Notify(service.ScenarioFinished{Result: result, At: time.Now()})
			}
		}
	}
}

func TestReportDirectoryWriterRefusesNonEmptyDir(t *testing.T) {
	leaked := service.ScenarioResult{Outcome: service.OutcomeFailed, Step: 1, StepStatus: service.StepStatusFailed, Err: fmt.Errorf("gitlab: 401 for %s", reportToken)}
	finishLeaking := func(exec *MockBasedSuiteRunner) {
		exec.On("Run", mock.Anything, mock.Anything).Run(finishAfter(func() {}, leaked)).Return(nil).Once()
	}
	tests := []struct {
		name      string
		existing  map[string]string
		mkdir     string
		reportDir string
		setup     func(exec *MockBasedSuiteRunner)
		wantErr   error
		wantMsg   string
	}{
		{
			name: "a folder holding a file is refused before any scenario", existing: map[string]string{"out/old.txt": "kept"}, reportDir: "out",
			setup: func(*MockBasedSuiteRunner) {}, wantErr: fs.ErrExist, wantMsg: "not empty",
		},
		{
			name: "a folder holding an empty folder is refused", mkdir: "out/old", reportDir: "out",
			setup: func(*MockBasedSuiteRunner) {}, wantErr: fs.ErrExist, wantMsg: "not empty",
		},
		{
			name: "a file in place of the folder is refused", existing: map[string]string{"out": "a file"}, reportDir: "out",
			setup: func(*MockBasedSuiteRunner) {}, wantErr: syscall.ENOTDIR, wantMsg: "report",
		},
		{name: "an absent folder is created, and its parents", reportDir: "out/runs/1", setup: finishLeaking},
		{name: "an empty folder is taken", mkdir: "out", reportDir: "out", setup: finishLeaking},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			files := map[string]string{"deploy.feature": reportDeployFeature}
			maps.Copy(files, tt.existing)
			dir := writeFiles(t, files)
			require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.FromSlash(tt.mkdir)), 0o755))
			exec := &MockBasedSuiteRunner{}
			tt.setup(exec)
			monitor, events := recordEvents()
			reportDir := filepath.Join(dir, filepath.FromSlash(tt.reportDir))
			plan := service.ExecutionPlan{Path: filepath.Join(dir, "deploy.feature"), ReportDir: reportDir, Monitor: monitor}

			// Act
			res, err := newReportService(exec).Run(t.Context(), plan)

			// Assert
			exec.AssertExpectations(t)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
				assert.Nil(t, res)
				assert.Empty(t, events(), "nothing ran")
				exec.AssertNotCalled(t, "Run", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			assert.FileExists(t, filepath.Join(reportDir, "overview.yaml"))
			report := readTree(t, reportDir)
			assert.Contains(t, report, "gitlab: 401 for ***", "the report is written behind the secret mask")
			assertNoSecret(t, report)
		})
	}
}

func TestReportDirectoryWriterFailureFailsTheRun(t *testing.T) {
	requireLockable(t)
	passed := service.ScenarioResult{Outcome: service.OutcomePassed, Step: 6, StepStatus: service.StepStatusPassed}
	tests := []struct {
		name   string
		result service.ScenarioResult
		// locked is the folder of the report that cannot be written once the run started, the
		// whole report when empty.
		locked      string
		wantVerdict string
		wantErr     error
		wantMsg     string
	}{
		{name: "a passed scenario stays passed", result: passed, wantErr: fs.ErrPermission, wantMsg: "report"},
		{
			name:    "a failed scenario stays failed, never errored",
			result:  service.ScenarioResult{Outcome: service.OutcomeFailed, Step: 5, StepStatus: service.StepStatusFailed, Err: errPipeline},
			wantErr: fs.ErrPermission, wantMsg: "report",
		},
		{
			name:   "the run's overview, still writable, says the run failed",
			result: passed, locked: "deploy", wantVerdict: "failed",
			wantErr: fs.ErrPermission, wantMsg: "report",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, map[string]string{"deploy.feature": reportDeployFeature})
			reportDir := filepath.Join(dir, "out")
			locked := filepath.Join(reportDir, tt.locked)
			t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
			// The suite runs once the report holds the run's start; from then on, nothing under locked can be written.
			lockReport := func() { _ = os.Chmod(locked, 0o000) }
			exec := &MockBasedSuiteRunner{}
			exec.On("Run", mock.Anything, mock.Anything).Run(finishAfter(lockReport, tt.result)).Return(nil).Once()
			monitor, events := recordEvents()
			plan := service.ExecutionPlan{Path: filepath.Join(dir, "deploy.feature"), ReportDir: reportDir, Monitor: monitor}

			// Act
			res, err := newReportService(exec).Run(t.Context(), plan)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.ErrorContains(t, err, tt.wantMsg)
			require.NotNil(t, res)
			require.Len(t, res.Results, 1)
			got := res.Results[0]
			assert.Equal(t, tt.result.Outcome, got.Outcome)
			assert.Equal(t, tt.result.Err, got.Err)
			notified := resultsOf(events())
			require.Len(t, notified, 1)
			assert.Equal(t, tt.result.Outcome, notified[0].Outcome)
			if tt.wantVerdict == "" {
				return
			}
			var overview runReport
			require.NoError(t, yaml.Unmarshal([]byte(readFile(t, filepath.Join(reportDir, "overview.yaml"))), &overview))
			assert.Equal(t, "finished", overview.Status)
			assert.Equal(t, tt.wantVerdict, overview.Verdict)
			assert.Contains(t, overview.Error, err.Error())
		})
	}
}

var errRouter = errors.New("telemetry: open traces.jsonl: disk full")

func TestScenarioTelemetryFileOpener(t *testing.T) {
	r := newReportRun(t)
	sec := time.Second
	passed := service.ScenarioResult{Outcome: service.OutcomePassed, Step: 6, StepStatus: service.StepStatusPassed, Duration: 12 * sec}
	startedDeploy := service.ScenarioStarted{Scenario: r.deploy, TraceID: reportTraceID, At: reportAt(sec)}
	deployDir := func(dir string) string { return filepath.Join(dir, "deploy", "Deploys-on-tag") }
	tests := []struct {
		name   string
		events []service.Event
		// setup sets the router's expectations, in the order they must happen, for the report at dir.
		setup   func(router *MockBasedTelemetryFileRouter, dir string)
		wantErr error
		wantMsg string
	}{
		{
			name:   "the run's start opens the run's files at the report's root",
			events: []service.Event{r.started()},
			setup: func(router *MockBasedTelemetryFileRouter, dir string) {
				router.On("Open", "", dir).Return(nil).Once()
			},
		},
		{
			name:   "a scenario's start opens its trace's files in its folder, its end closes them",
			events: []service.Event{r.started(), startedDeploy, finished(r.deploy, 13*sec, passed)},
			setup: func(router *MockBasedTelemetryFileRouter, dir string) {
				mock.InOrder(
					router.On("Open", "", dir).Return(nil).Once(),
					router.On("Open", reportTraceID, deployDir(dir)).Return(nil).Once(),
					router.On("Close", reportTraceID).Return(nil).Once(),
				)
			},
		},
		{
			name: "a scenario started without a trace id opens and closes nothing",
			events: []service.Event{
				r.started(), service.ScenarioStarted{Scenario: r.deploy, At: reportAt(sec)}, finished(r.deploy, 13*sec, passed),
			},
			setup: func(router *MockBasedTelemetryFileRouter, dir string) {
				router.On("Open", "", dir).Return(nil).Once()
			},
		},
		{
			name: "a scenario that never started closes nothing",
			events: []service.Event{
				r.started(), service.RunDraining{At: reportAt(sec)},
				finished(r.deploy, sec, service.ScenarioResult{Outcome: service.OutcomeSkipped, Reason: service.OutcomeReasonDrained, Err: errDrained}),
			},
			setup: func(router *MockBasedTelemetryFileRouter, dir string) {
				router.On("Open", "", dir).Return(nil).Once()
			},
		},
		{
			name:   "the run's files that cannot be opened fail the report",
			events: []service.Event{r.started()},
			setup: func(router *MockBasedTelemetryFileRouter, dir string) {
				router.On("Open", "", dir).Return(errRouter).Once()
			},
			wantErr: errRouter, wantMsg: "execution: report",
		},
		{
			name:   "a scenario's files that cannot be opened fail the report, and are not closed",
			events: []service.Event{r.started(), startedDeploy, finished(r.deploy, 13*sec, passed)},
			setup: func(router *MockBasedTelemetryFileRouter, dir string) {
				router.On("Open", "", dir).Return(nil).Once()
				router.On("Open", reportTraceID, deployDir(dir)).Return(errRouter).Once()
			},
			wantErr: errRouter, wantMsg: "execution: report",
		},
		{
			name:   "a scenario's files that cannot be closed fail the report",
			events: []service.Event{r.started(), startedDeploy, finished(r.deploy, 13*sec, passed)},
			setup: func(router *MockBasedTelemetryFileRouter, dir string) {
				router.On("Open", "", dir).Return(nil).Once()
				router.On("Open", reportTraceID, deployDir(dir)).Return(nil).Once()
				router.On("Close", reportTraceID).Return(errRouter).Once()
			},
			wantErr: errRouter, wantMsg: "execution: report",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := filepath.Join(t.TempDir(), "out")
			router := &MockBasedTelemetryFileRouter{}
			router.Test(t)
			tt.setup(router, dir)

			// Act
			err := writeReport(t, dir, "", r.features, tt.events, router)

			// Assert
			router.AssertExpectations(t)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
		})
	}
}
