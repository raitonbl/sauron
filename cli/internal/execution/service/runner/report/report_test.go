package report

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	sdkstep "github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/pkg/event"
	pkgfs "github.com/raitonbl/sauron/cli/pkg/fs"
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
	// The configuration's secrets, which no report file may hold, and a parameter, which is not one.
	reportToken          = "glpat-s3cr3t-token"
	reportPluginPassword = "plugin-s3cr3t"
	reportParameterName  = "release_token"
	reportParameterValue = "p4ram-value"
)

var (
	reportBuildInfo = config.BuildInfo{Name: "sauron", Version: "1.4.0", Hash: "abc1234"}
	reportEpoch     = time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)

	errPipeline      = &sdkstep.MismatchError{Expected: "SUCCEEDED", Actual: "FAILED", Err: errors.New("gitlab: pipeline 123: failed\njob deploy: exit 1")}
	errUndo          = errors.New("undo: delete branch release/1: 403")
	errFolder        = errors.New("setup: scenario folder: disk full")
	errUndefinedStep = fmt.Errorf("runner: step not implemented: %q", `the project "group/x"`)
	errSuite         = errors.New("runner: suite db: boom")
)

// The plugins the plan names: the report writes these, never the configuration's.
var reportPlugins = []model.Plugin{{Alias: "acme", Name: "acme", Version: "0.3.1", File: "/opt/sauron/acme"}}

func reportConfig() config.Configuration {
	return config.Configuration{
		Repository:  config.Repository{Kind: "gitlab", URL: "https://gitlab.local", Token: reportToken},
		Engines:     map[string]config.Engine{"ci": {Ref: "repository", Default: true}},
		Execution:   config.Execution{ScenarioTimeout: 30 * time.Minute},
		Concurrency: 2,
		Parameters:  map[string]string{reportParameterName: reportParameterValue},
		Plugins:     map[string]config.Plugin{"acme": {File: "/opt/sauron/acme", Settings: map[string]any{"password": reportPluginPassword}}},
	}
}

func reportAt(d time.Duration) time.Time { return reportEpoch.Add(d) }

// Every key set: a merge request whose event came at 12:00:04 in UTC+2, and two runs.
func reportActivity() model.EngineActivity {
	return model.EngineActivity{
		Branch:          "sauron/answers-on-health",
		Commit:          "9fceb02d0ae598e95dc970b74767f19372d61af8",
		CommitMessage:   "test(sauron): change made by sauron-cli execution nightly (01JDZ8K3V7Q2M4N6P8R0S2T4V6)",
		CommitURL:       "https://gitlab.local/group/x/-/commit/9fceb02d0ae598e95dc970b74767f19372d61af8",
		MergeRequestID:  42,
		MergeRequestURL: "https://gitlab.local/group/x/-/merge_requests/42",
		GitEvent:        "merge_request",
		GitEventAt:      reportAt(4 * time.Second).In(time.FixedZone("UTC+2", 2*60*60)),
		Workflows: []model.WorkflowRun{
			{ID: "1001", URL: "https://gitlab.local/group/x/-/pipelines/1001"},
			{ID: "1002", URL: "https://gitlab.local/group/x/-/pipelines/1002"},
		},
	}
}

const (
	reportRunID          = "01JDZ8K3V7Q2M4N6P8R0S2T4V6"
	reportDeployID       = "01JDZ9A0B1C2D3E4F5G6H7J8K9"
	reportSmokeID        = "01JDZ9A0B1C2D3E4F5G6H7J8KA"
	reportDeployScenario = "01JDZA00000000000000000000"
	reportHealthScenario = "01JDZA00000000000000000001"
	reportStepless       = "01JDZA00000000000000000002"
	reportRunName        = "Release check"
	reportRunPath        = "/home/dev/features"
)

// The features of the report tests as the run plans them, and their scenarios as
// the suite runner reports them: it parses the files again, with ids of its own.
type reportRun struct {
	features                 []model.FeatureFile
	deploy, health, stepless model.SourcedPickle
}

func newReportRun(t *testing.T) reportRun {
	t.Helper()
	deploy := parseFeature(t, "deploy.feature", reportDeployFeature)
	smoke := parseFeature(t, "smoke.feature", reportSmokeFeature)
	return reportRun{
		features: []model.FeatureFile{
			plannedFeature(t, "deploy.feature", reportDeployFeature, reportDeployID, reportDeployScenario),
			plannedFeature(t, "smoke.feature", reportSmokeFeature, reportSmokeID, reportHealthScenario, reportStepless),
		},
		deploy:   model.SourcedPickle{Source: deploy.Source, Pickle: deploy.Pickles[0]},
		health:   model.SourcedPickle{Source: smoke.Source, Pickle: smoke.Pickles[0]},
		stepless: model.SourcedPickle{Source: smoke.Source, Pickle: smoke.Pickles[1]},
	}
}

func (r reportRun) started() model.RunStartedEvent {
	features, planned := featuresAndScenariosOf(r.features)
	return model.RunStartedEvent{RunID: reportRunID, Name: reportRunName, Path: reportRunPath, At: reportEpoch, Features: features, Scenarios: planned}
}

// The span id of a step at index: step 4's is 7a1f0c22d4e5b6a7.
func reportSpanID(index int) string {
	return fmt.Sprintf("7a1f0c22d4e5b6%02x", 0xa3+index)
}

// The StepStartedEvent of s's step index at start, and its StepFinishedEvent took later.
func step(s model.SourcedPickle, index int, start, took time.Duration, status model.StepStatus, err error) []model.Event {
	return []model.Event{
		model.StepStartedEvent{Scenario: s, Index: index, SpanID: reportSpanID(index), At: reportAt(start)},
		model.StepFinishedEvent{Scenario: s, Index: index, Status: status, Err: err, At: reportAt(start + took)},
	}
}

// s's steps from first to before last, started every 2s from 1s on, each passing in 1s.
func passedSteps(s model.SourcedPickle, first, last int) []model.Event {
	var events []model.Event
	for i := first; i < last; i++ {
		events = append(events, step(s, i, time.Duration(1+2*i)*time.Second, time.Second, model.StepStatusPassed, nil)...)
	}
	return events
}

func finished(s model.SourcedPickle, at time.Duration, result model.ScenarioResult) model.ScenarioFinishedEvent {
	result.Scenario = s
	return model.ScenarioFinishedEvent{Result: result, At: reportAt(at)}
}

// The events of the deploy scenario for each way it ends, from RunStartedEvent on.
func (r reportRun) deployEvents() map[string][]model.Event {
	s, sec := r.deploy, time.Second
	started := model.ScenarioStartedEvent{Scenario: s, TraceID: reportTraceID, At: reportAt(sec)}
	allPassed := passedSteps(s, 0, 6)
	return map[string][]model.Event{
		"passed": slices.Concat([]model.Event{r.started(), started}, allPassed, []model.Event{
			finished(s, 13*sec, model.ScenarioResult{Outcome: model.OutcomePassed, Duration: 12 * sec}),
		}),
		"failed": slices.Concat([]model.Event{r.started(), started}, passedSteps(s, 0, 4),
			step(s, 4, 9*sec, sec, model.StepStatusFailed, errPipeline),
			step(s, 5, 10*sec, 0, model.StepStatusSkipped, nil),
			[]model.Event{finished(s, 13*sec, model.ScenarioResult{Outcome: model.OutcomeFailed, Duration: 12 * sec, Err: errPipeline})},
		),
		"cleanup failed": slices.Concat([]model.Event{r.started(), started}, allPassed, []model.Event{
			finished(s, 13*sec, model.ScenarioResult{Outcome: model.OutcomeFailed, Duration: 12 * sec, Err: errUndo}),
		}),
		"setup failed": slices.Concat([]model.Event{r.started(), started},
			step(s, 0, sec, 0, model.StepStatusSkipped, nil), step(s, 1, sec, 0, model.StepStatusSkipped, nil),
			step(s, 2, sec, 0, model.StepStatusSkipped, nil), step(s, 3, sec, 0, model.StepStatusSkipped, nil),
			step(s, 4, sec, 0, model.StepStatusSkipped, nil), step(s, 5, sec, 0, model.StepStatusSkipped, nil),
			[]model.Event{finished(s, 2*sec, model.ScenarioResult{Outcome: model.OutcomeErrored, Duration: sec, Err: errFolder})},
		),
		"errored before it started": {r.started(),
			finished(s, 0, model.ScenarioResult{Outcome: model.OutcomeErrored, Err: errFolder}),
		},
		"stopped after a step passed, before the last": slices.Concat([]model.Event{r.started(), started}, passedSteps(s, 0, 3), []model.Event{
			finished(s, 7*sec, model.ScenarioResult{Outcome: model.OutcomeFailed, Duration: 6 * sec, Err: errUndo}),
		}),
		"drained": {r.started(), model.RunDrainingEvent{At: reportAt(10 * sec)},
			finished(s, 10*sec, model.ScenarioResult{Outcome: model.OutcomeSkipped, Reason: model.OutcomeReasonDrained, Err: errDrained}),
		},
		"timed out": slices.Concat([]model.Event{r.started(), started}, passedSteps(s, 0, 3),
			step(s, 3, 7*sec, 29*time.Minute+54*sec, model.StepStatusFailed, context.DeadlineExceeded),
			step(s, 4, 30*time.Minute+sec, 0, model.StepStatusSkipped, nil),
			step(s, 5, 30*time.Minute+sec, 0, model.StepStatusSkipped, nil),
			[]model.Event{finished(s, 30*time.Minute+2*sec, model.ScenarioResult{
				Outcome: model.OutcomeFailed, Reason: model.OutcomeReasonTimedOut,
				Duration: 30*time.Minute + sec, Err: context.DeadlineExceeded,
			})},
		),
		"cancelled": slices.Concat([]model.Event{r.started(), started}, passedSteps(s, 0, 2),
			[]model.Event{model.StepStartedEvent{Scenario: s, Index: 2, SpanID: reportSpanID(2), At: reportAt(5 * sec)}},
			[]model.Event{model.RunCancellingEvent{At: reportAt(5*sec + 500*time.Millisecond)}},
			[]model.Event{model.StepFinishedEvent{Scenario: s, Index: 2, Status: model.StepStatusCancelled, Err: context.Canceled, At: reportAt(5*sec + 600*time.Millisecond)}},
			step(s, 3, 6*sec, 0, model.StepStatusSkipped, nil), step(s, 4, 6*sec, 0, model.StepStatusSkipped, nil),
			step(s, 5, 6*sec, 0, model.StepStatusSkipped, nil),
			[]model.Event{finished(s, 7*sec, model.ScenarioResult{
				Outcome: model.OutcomeCancelled, Duration: 6 * sec, Err: context.Canceled,
			})},
		),
		"undefined": slices.Concat([]model.Event{r.started(), started},
			step(s, 0, sec, 0, model.StepStatusErrored, errUndefinedStep),
			step(s, 1, sec, 0, model.StepStatusSkipped, nil), step(s, 2, sec, 0, model.StepStatusSkipped, nil),
			step(s, 3, sec, 0, model.StepStatusSkipped, nil), step(s, 4, sec, 0, model.StepStatusSkipped, nil),
			step(s, 5, sec, 0, model.StepStatusSkipped, nil),
			[]model.Event{finished(s, 2*sec, model.ScenarioResult{
				Outcome: model.OutcomeErrored, Reason: model.OutcomeReasonUndefined,
				Duration: sec, Err: errUndefinedStep,
			})},
		),
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

func readGolden(t *testing.T, name string) string {
	t.Helper()
	return readFile(t, filepath.Join("testdata", name))
}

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
	for _, secret := range []string{reportToken, reportPluginPassword} {
		assert.NotContains(t, content, secret)
	}
}

const reportOutlineFeature = `Feature: Rows

  Scenario Outline: Row
    Given the value <v>

    Examples:
      | v |
      | 1 |
      | 2 |
`

type reportFile struct {
	content string
	modTime time.Time
}

func reportFiles(t *testing.T, dir string) map[string]reportFile {
	t.Helper()
	files := map[string]reportFile{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = reportFile{content: readFile(t, path), modTime: info.ModTime()}
		return nil
	}))
	return files
}

func overviewLineOf(t *testing.T, overview, id string) string {
	t.Helper()
	for line := range strings.Lines(overview) {
		if strings.Contains(line, "{id: "+id+",") {
			return line
		}
	}
	require.Failf(t, "no index line", "for %s in:\n%s", id, overview)
	return ""
}

// Every value of a key named id or ending in Id in the YAML document content.
func idsOf(t *testing.T, content string) []string {
	t.Helper()
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte(content), &doc))
	var ids []string
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(n.Content); i += 2 {
				key := n.Content[i].Value
				if (key == "id" || strings.HasSuffix(key, "Id")) && key != "traceId" && key != "spanId" {
					ids = append(ids, n.Content[i+1].Value)
				}
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(&doc)
	return ids
}

func assertEveryScenarioHasItsFiles(t *testing.T, dir string, _ map[string]reportFile) {
	t.Helper()
	files := reportFiles(t, dir)
	for _, scenario := range []string{"deploy/Deploys-on-tag", "smoke/Answers-on-health", "smoke/Has-no-steps"} {
		assert.Contains(t, files, scenario+"/scenario.yaml")
		assert.Contains(t, files, scenario+"/bdd.txt")
		assert.NotContains(t, files, scenario+"/overview.yaml")
	}
	assert.Contains(t, files, "overview.yaml")
}

func assertIDsAreThePlans(t *testing.T, dir string, _ map[string]reportFile) {
	t.Helper()
	plan := []string{reportRunID, reportDeployID, reportSmokeID, reportDeployScenario, reportHealthScenario, reportStepless}
	for path, f := range reportFiles(t, dir) {
		if !strings.HasSuffix(path, ".yaml") {
			continue
		}
		ids := idsOf(t, f.content)
		assert.NotEmpty(t, ids, path)
		for _, id := range ids {
			_, err := ulid.ParseStrict(id)
			require.NoError(t, err, "%s: %s", path, id)
			assert.Contains(t, plan, id, path)
		}
	}
}

func TestWriter(t *testing.T) {
	r := newReportRun(t)
	deploy := r.deployEvents()
	sec := time.Second
	outline := plannedFeature(t, "rows.feature", reportOutlineFeature, reportDeployID, reportDeployScenario, reportHealthScenario)
	outlineFeatures, outlinePlanned := featuresAndScenariosOf([]model.FeatureFile{outline})
	runnerOutline := parseFeature(t, "rows.feature", reportOutlineFeature)
	healthRunning := []model.Event{r.started(), model.ScenarioStartedEvent{Scenario: r.health, TraceID: reportTraceID, At: reportAt(sec)}}
	failedDeploy := finished(r.deploy, 13*sec, model.ScenarioResult{Outcome: model.OutcomeFailed, Duration: 12 * sec, Err: errPipeline})
	tests := []struct {
		name string
		// Consumed in turn: before first, then the report's files are read, then when.
		before, when []model.Event
		mkdir        string
		assert       func(t *testing.T, dir string, before map[string]reportFile)
		wantErr      error
		wantMsg      string
	}{
		{
			name:   "every scenario's files exist from the run's start",
			when:   []model.Event{r.started()},
			assert: assertEveryScenarioHasItsFiles,
		},
		{
			name:   "a step that starts rewrites scenario.yaml",
			before: healthRunning,
			when:   []model.Event{model.StepStartedEvent{Scenario: r.health, Index: 0, SpanID: "461313b1ba33ae35", At: reportAt(2 * sec)}},
			assert: func(t *testing.T, dir string, _ map[string]reportFile) {
				var got scenarioReport
				require.NoError(t, yaml.Unmarshal([]byte(readFile(t, filepath.Join(dir, "smoke", "Answers-on-health", "scenario.yaml"))), &got))
				require.Len(t, got.Step, 2)
				assert.Equal(t, model.StateRunning, got.Step[0].State)
				assert.Equal(t, "461313b1ba33ae35", got.Step[0].SpanID)
			},
		},
		{
			name:   "activity rewrites scenario.yaml only",
			before: append(slices.Clone(healthRunning), model.StepStartedEvent{Scenario: r.health, Index: 0, At: reportAt(2 * sec)}),
			when:   []model.Event{model.ScenarioEngineActivityChangedEvent{Scenario: r.health, Activity: reportActivity(), At: reportAt(3 * sec)}},
			assert: func(t *testing.T, dir string, before map[string]reportFile) {
				after := reportFiles(t, dir)
				assert.Equal(t, before["smoke/Answers-on-health/bdd.txt"], after["smoke/Answers-on-health/bdd.txt"])
				assert.Equal(t, before["overview.yaml"], after["overview.yaml"])
				assert.NotEqual(t, before["smoke/Answers-on-health/scenario.yaml"].content, after["smoke/Answers-on-health/scenario.yaml"].content)
				assert.Contains(t, after["smoke/Answers-on-health/scenario.yaml"].content, "engine:")
			},
		},
		{
			name:   "a scenario's start and end rewrite the index",
			before: []model.Event{r.started(), model.ScenarioStartedEvent{Scenario: r.deploy, TraceID: reportTraceID, At: reportAt(sec)}},
			when:   []model.Event{failedDeploy},
			assert: func(t *testing.T, dir string, before map[string]reportFile) {
				was := before["overview.yaml"].content
				assert.Contains(t, overviewLineOf(t, was, reportDeployScenario), "state: RUNNING")
				assert.Contains(t, was, "scenarioCount: {PENDING: 2, RUNNING: 1, PASSED: 0, FAILED: 0,")
				now := readFile(t, filepath.Join(dir, "overview.yaml"))
				assert.Contains(t, overviewLineOf(t, now, reportDeployScenario), "state: FAILED")
				assert.Contains(t, now, "scenarioCount: {PENDING: 2, RUNNING: 0, PASSED: 0, FAILED: 1,")
			},
		},
		{
			name: "ids are the plan's",
			when: slices.Concat(deploy["failed"], []model.Event{
				model.ScenarioStartedEvent{Scenario: r.health, TraceID: reportTraceID, At: reportAt(sec)},
				model.StepStartedEvent{Scenario: r.health, Index: 0, At: reportAt(sec)},
				finished(r.health, 2*sec, model.ScenarioResult{Outcome: model.OutcomePassed, Duration: sec}),
				model.RunFinishedEvent{At: reportAt(14 * sec)},
			}),
			assert: assertIDsAreThePlans,
		},
		{
			name: "two outline rows with one name",
			when: []model.Event{
				model.RunStartedEvent{RunID: reportRunID, At: reportEpoch, Features: outlineFeatures, Scenarios: outlinePlanned},
				model.ScenarioStartedEvent{Scenario: model.SourcedPickle{Source: runnerOutline.Source, Pickle: runnerOutline.Pickles[1]}, At: reportAt(sec)},
			},
			assert: func(t *testing.T, dir string, _ map[string]reportFile) {
				files := reportFiles(t, dir)
				assert.Contains(t, files, "rows/Row/scenario.yaml")
				assert.Contains(t, files, "rows/Row[2]/scenario.yaml")
				overview := files["overview.yaml"].content
				first, second := overviewLineOf(t, overview, reportDeployScenario), overviewLineOf(t, overview, reportHealthScenario)
				assert.Contains(t, first, "line: 8, state: PENDING")
				assert.Contains(t, first, "directory: rows/Row}")
				assert.Contains(t, second, "line: 9, state: RUNNING")
				assert.Contains(t, second, "directory: 'rows/Row[2]'}")
			},
		},
		{
			name:   "cancel",
			before: []model.Event{r.started(), model.RunCancellingEvent{At: reportAt(sec)}},
			when:   []model.Event{model.RunFinishedEvent{At: reportAt(2 * sec)}},
			assert: func(t *testing.T, dir string, before map[string]reportFile) {
				assert.Regexp(t, `(?m)^state: CANCELLING$`, before["overview.yaml"].content)
				assert.Regexp(t, `(?m)^state: STOPPED$`, readFile(t, filepath.Join(dir, "overview.yaml")))
			},
		},
		{
			name: "a bdd.txt that cannot be written fails the report", when: deploy["passed"], mkdir: "deploy/Deploys-on-tag/bdd.txt",
			wantErr: fs.ErrExist, wantMsg: "bdd.txt",
		},
		{
			name: "a scenario.yaml that cannot be written fails the report", when: deploy["passed"], mkdir: "deploy/Deploys-on-tag/scenario.yaml",
			wantErr: fs.ErrExist, wantMsg: "scenario.yaml",
		},
		{
			name: "an overview.yaml that cannot be written fails the report", when: []model.Event{r.started()}, mkdir: "overview.yaml",
			wantErr: fs.ErrExist, wantMsg: "overview.yaml",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := filepath.Join(t.TempDir(), "out")
			w, err := NewWriter(dir, reportPlugins, reportBuildInfo, reportConfig())
			require.NoError(t, err)
			require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.FromSlash(tt.mkdir)), 0o755))
			w.Consume(envelopesOf(tt.before...))
			before := reportFiles(t, dir)

			// Act
			w.Consume(envelopesOf(tt.when...))
			err = w.Err()

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			tt.assert(t, dir, before)
			assertNoSecret(t, readTree(t, dir))
		})
	}
}

func TestNewWriter(t *testing.T) {
	holdingAFile := func(t *testing.T) string {
		t.Helper()
		path := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(path, "kept.txt"), []byte("kept"), 0o600))
		return path
	}
	aFile := func(t *testing.T) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "out")
		require.NoError(t, os.WriteFile(path, []byte("kept"), 0o600))
		return path
	}
	tests := []struct {
		name    string
		path    func(t *testing.T) string
		wantErr error
		wantMsg func(path string) string
	}{
		{name: "a missing directory", path: func(t *testing.T) string { return filepath.Join(t.TempDir(), "a", "b") }},
		{name: "an empty directory", path: func(t *testing.T) string { return t.TempDir() }},
		{
			name: "a directory that is not empty", path: holdingAFile,
			wantErr: fs.ErrExist,
			wantMsg: func(path string) string { return "runner: report: " + path + " is not empty: file already exists" },
		},
		{
			name: "a file", path: aFile,
			wantErr: pkgfs.ErrNotDir,
			wantMsg: func(string) string { return "runner: report: not a directory" },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			path := tt.path(t)

			// Act
			w, err := NewWriter(path, reportPlugins, reportBuildInfo, reportConfig())

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.EqualError(t, err, tt.wantMsg(path))
				return
			}
			require.NoError(t, err)
			assert.NotNil(t, w)
			assert.DirExists(t, path)
		})
	}
}

func TestWriterConsume(t *testing.T) {
	r := newReportRun(t)
	tests := []struct {
		name   string
		mkdir  string
		events []model.Event
		assert func(t *testing.T, dir string, err error)
	}{
		{
			name: "an empty stream writes nothing and has no error",
			assert: func(t *testing.T, dir string, err error) {
				require.NoError(t, err)
				assert.NoFileExists(t, filepath.Join(dir, "overview.yaml"))
			},
		},
		{
			name:   "a write error is kept and the writing goes on",
			mkdir:  "deploy/Deploys-on-tag/bdd.txt",
			events: append(slices.Clone(r.deployEvents()["passed"]), model.RunFinishedEvent{At: reportAt(14 * time.Second)}),
			assert: func(t *testing.T, dir string, err error) {
				require.ErrorContains(t, err, "runner: report:")
				var got struct {
					State string `yaml:"state"`
					Error string `yaml:"error"`
				}
				require.NoError(t, yaml.Unmarshal([]byte(readFile(t, filepath.Join(dir, "overview.yaml"))), &got))
				assert.Contains(t, got.Error, "runner: report:")
				assert.Contains(t, got.Error, "bdd.txt")
			},
		},
		{
			name:  "a scenario write left for the run's end still fails the run",
			mkdir: "deploy/Deploys-on-tag/bdd.txt",
			events: []model.Event{
				r.started(),
				model.ScenarioStartedEvent{Scenario: r.deploy, TraceID: reportTraceID, At: reportAt(time.Second)},
				model.StepStartedEvent{Scenario: r.deploy, Index: 0, At: reportAt(time.Second)},
				model.RunFinishedEvent{At: reportAt(2 * time.Second)},
			},
			assert: func(t *testing.T, dir string, err error) {
				require.ErrorContains(t, err, "bdd.txt")
				var got struct {
					Error string `yaml:"error"`
				}
				require.NoError(t, yaml.Unmarshal([]byte(readFile(t, filepath.Join(dir, "overview.yaml"))), &got))
				assert.Contains(t, got.Error, "bdd.txt")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := filepath.Join(t.TempDir(), "out")
			w, err := NewWriter(dir, reportPlugins, reportBuildInfo, reportConfig())
			require.NoError(t, err)
			require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.FromSlash(tt.mkdir)), 0o755))

			// Act
			w.Consume(envelopesOf(tt.events...))

			// Assert
			tt.assert(t, dir, w.Err())
		})
	}
}

func TestWriterConsumeScenarioFiles(t *testing.T) {
	r := newReportRun(t)
	deploy := r.deployEvents()
	runFinished := model.RunFinishedEvent{At: reportAt(time.Hour)}
	tests := []struct {
		name               string
		events             []model.Event
		scenario, bdd string
	}{
		{name: "failed", events: append(slices.Clone(deploy["failed"]), runFinished), scenario: "scenario_failed.yaml", bdd: "bdd_failed.txt"},
		{name: "timed out", events: append(slices.Clone(deploy["timed out"]), runFinished), scenario: "scenario_timed_out.yaml", bdd: "bdd_timed_out.txt"},
		{name: "cancelled", events: append(slices.Clone(deploy["cancelled"]), runFinished), scenario: "scenario_cancelled.yaml", bdd: "bdd_cancelled.txt"},
		{name: "a stream closed before RunFinishedEvent", events: deploy["drained"], scenario: "scenario_drained.yaml", bdd: "bdd_drained.txt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := filepath.Join(t.TempDir(), "out")
			w, err := NewWriter(dir, reportPlugins, reportBuildInfo, reportConfig())
			require.NoError(t, err)

			// Act
			w.Consume(envelopesOf(tt.events...))

			// Assert
			require.NoError(t, w.Err())
			folder := filepath.Join(dir, "deploy", "Deploys-on-tag")
			assert.Equal(t, readGolden(t, tt.scenario), readFile(t, filepath.Join(folder, "scenario.yaml")))
			assert.Equal(t, readGolden(t, tt.bdd), readFile(t, filepath.Join(folder, "bdd.txt")))
		})
	}
}

func TestWriterApplyScenarioFinished(t *testing.T) {
	// Arrange
	r := newReportRun(t)
	events := r.deployEvents()["passed"]
	dir := filepath.Join(t.TempDir(), "out")
	w, err := NewWriter(dir, reportPlugins, reportBuildInfo, reportConfig())
	require.NoError(t, err)
	for _, e := range events[:len(events)-1] {
		w.apply(e)
	}

	// Act
	w.apply(events[len(events)-1])

	// Assert
	require.NoError(t, w.Err())
	assert.Equal(t, readGolden(t, "bdd_passed.txt"), readFile(t, filepath.Join(dir, "deploy", "Deploys-on-tag", "bdd.txt")))
	assert.FileExists(t, filepath.Join(dir, "deploy", "Deploys-on-tag", "scenario.yaml"))
	assert.NoFileExists(t, filepath.Join(dir, "smoke", "Answers-on-health", "scenario.yaml"), "a scenario still running waits for the writer to catch up")
}

func TestWriterConsumeCatchUp(t *testing.T) {
	r := newReportRun(t)
	sec := time.Second
	deployStarted := model.ScenarioStartedEvent{Scenario: r.deploy, TraceID: reportTraceID, At: reportAt(sec)}
	overviewOf := func(t *testing.T, root string) executionReport {
		t.Helper()
		var got executionReport
		require.NoError(t, yaml.Unmarshal([]byte(readFile(t, filepath.Join(root, "overview.yaml"))), &got))
		return got
	}
	tests := []struct {
		name   string
		events []model.Event
		act    func(t *testing.T, w *Writer, root string, events []model.Event)
	}{
		{
			name:   "a writer behind its events writes the final overview once the stream ends",
			events: r.reportRunEvents()["failed"],
			act: func(t *testing.T, w *Writer, root string, events []model.Event) {
				w.Consume(envelopesOf(events...))

				require.NoError(t, w.Err())
				assert.Equal(t, readGolden(t, "execution_failed.yaml"), readFile(t, filepath.Join(root, "overview.yaml")))
			},
		},
		{
			name:   "a writer that has caught up writes after each change",
			events: []model.Event{r.started(), deployStarted},
			act: func(t *testing.T, w *Writer, root string, events []model.Event) {
				synctest.Test(t, func(t *testing.T) {
					ch := make(chan event.Envelope[model.Event], 1)
					done := make(chan struct{})
					go func() {
						defer close(done)
						w.Consume(ch)
					}()

					ch <- event.Envelope[model.Event]{Event: events[0]}
					synctest.Wait()
					started := overviewOf(t, root)
					assert.Equal(t, model.ExecutionStateRunning, started.State)
					assert.Equal(t, 0, started.ScenarioCount.Running)

					ch <- event.Envelope[model.Event]{Event: events[1]}
					synctest.Wait()
					assert.Equal(t, 1, overviewOf(t, root).ScenarioCount.Running)

					close(ch)
					<-done
					require.NoError(t, w.Err())
				})
			},
		},
		{
			name: "a writer that has caught up rewrites a scenario's files after each change",
			events: []model.Event{
				r.started(), deployStarted,
				model.StepStartedEvent{Scenario: r.deploy, Index: 0, SpanID: reportSpanID(0), At: reportAt(sec)},
				model.StepFinishedEvent{Scenario: r.deploy, Index: 0, Status: model.StepStatusPassed, At: reportAt(2 * sec)},
			},
			act: func(t *testing.T, w *Writer, root string, events []model.Event) {
				folder := filepath.Join(root, "deploy", "Deploys-on-tag")
				scenarioOf := func(t *testing.T) scenarioReport {
					t.Helper()
					var got scenarioReport
					require.NoError(t, yaml.Unmarshal([]byte(readFile(t, filepath.Join(folder, "scenario.yaml"))), &got))
					return got
				}
				synctest.Test(t, func(t *testing.T) {
					ch := make(chan event.Envelope[model.Event], 1)
					done := make(chan struct{})
					go func() {
						defer close(done)
						w.Consume(ch)
					}()

					ch <- event.Envelope[model.Event]{Event: events[0]}
					synctest.Wait()
					assert.Equal(t, model.StatePending, scenarioOf(t).State)
					pendingBDD := readFile(t, filepath.Join(folder, "bdd.txt"))

					ch <- event.Envelope[model.Event]{Event: events[1]}
					synctest.Wait()
					assert.Equal(t, model.StateRunning, scenarioOf(t).State)

					ch <- event.Envelope[model.Event]{Event: events[2]}
					synctest.Wait()
					assert.Equal(t, model.StateRunning, scenarioOf(t).Step[0].State)

					ch <- event.Envelope[model.Event]{Event: events[3]}
					synctest.Wait()
					assert.Equal(t, model.StatePassed, scenarioOf(t).Step[0].State)
					assert.NotEqual(t, pendingBDD, readFile(t, filepath.Join(folder, "bdd.txt")))

					close(ch)
					<-done
					require.NoError(t, w.Err())
				})
			},
		},
		{
			name:   "a stream closed before RunFinishedEvent writes the last overview",
			events: []model.Event{r.started(), deployStarted},
			act: func(t *testing.T, w *Writer, root string, events []model.Event) {
				w.Consume(envelopesOf(events...))

				require.NoError(t, w.Err())
				assert.Equal(t, 1, overviewOf(t, root).ScenarioCount.Running)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := filepath.Join(t.TempDir(), "out")
			w, err := NewWriter(root, reportPlugins, reportBuildInfo, reportConfig())
			require.NoError(t, err)

			// Act and assert
			tt.act(t, w, root, tt.events)
		})
	}
}

func TestWriterPlugins(t *testing.T) {
	r := newReportRun(t)
	tests := []struct {
		name    string
		plugins []model.Plugin
		want    []string
		absent  []string
	}{
		{
			name: "the plan's plugins, in its order, one line each",
			plugins: []model.Plugin{
				{Alias: "npm", Name: "npm", Version: "0.3.1", File: "/opt/sauron/npm"},
				{Alias: "npm-private", Name: "npm", Version: "0.3.1", File: "npm.plugin"},
			},
			want: []string{
				"plugin:",
				"  - {alias: npm, name: npm, version: 0.3.1, file: /opt/sauron/npm}",
				"  - {alias: npm-private, name: npm, version: 0.3.1, file: npm.plugin}",
			},
		},
		{
			name: "only alias, name, version and file are written",
			plugins: []model.Plugin{{
				Alias: "npm", Name: "npm", Description: "npm registry", Version: "0.3.1", File: "npm.plugin",
				Settings: []model.PluginSetting{{Key: "url", Value: "https://npm.local"}},
			}},
			want:   []string{"plugin:", "  - {alias: npm, name: npm, version: 0.3.1, file: npm.plugin}"},
			absent: []string{"npm registry", "npm.local"},
		},
		{name: "no plugin: no plugin key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := filepath.Join(t.TempDir(), "out")
			w, err := NewWriter(dir, tt.plugins, reportBuildInfo, reportConfig())
			require.NoError(t, err)

			// Act
			w.Consume(envelopesOf(r.started()))
			require.NoError(t, w.Err())

			// Assert
			overview := readFile(t, filepath.Join(dir, "overview.yaml"))
			for _, absent := range tt.absent {
				assert.NotContains(t, overview, absent)
			}
			if tt.want == nil {
				assert.NotRegexp(t, `(?m)^plugin:`, overview)
				return
			}
			assert.Contains(t, overview, strings.Join(tt.want, "\n")+"\n")
			var got struct {
				Plugin []map[string]string `yaml:"plugin"`
			}
			require.NoError(t, yaml.Unmarshal([]byte(overview), &got))
			assert.Len(t, got.Plugin, len(tt.plugins))
		})
	}
}

func TestWriteFileAtomically(t *testing.T) {
	t.Run("a reader never sees a partial file", func(t *testing.T) {
		// Arrange
		p := filepath.Join(t.TempDir(), "overview.yaml")
		contents := []string{strings.Repeat("a", 64<<10), strings.Repeat("b", 64<<10)}
		require.NoError(t, (&Writer{}).writeFileAtomically(p, []byte(contents[0])))

		// Act
		reads := readWhileWriting(t, p, contents, 200)

		// Assert
		for _, r := range reads {
			assert.Contains(t, contents, r, "partial read of %d bytes", len(r))
		}
	})

	t.Run("no temporary file is left", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		p := filepath.Join(dir, "scenario.yaml")

		// Act
		for i := range 5 {
			require.NoError(t, (&Writer{}).writeFileAtomically(p, []byte(strconv.Itoa(i))))
		}

		// Assert
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		assert.Equal(t, "scenario.yaml", entries[0].Name())
	})

	t.Run("a failed write keeps the previous file", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		p := filepath.Join(dir, "overview.yaml")
		require.NoError(t, os.WriteFile(p, []byte("old"), 0o644))
		require.NoError(t, os.Chmod(dir, 0o555))
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		if f, err := os.CreateTemp(dir, "probe"); err == nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
			t.Skip("a read-only folder does not refuse writes here")
		}

		// Act
		err := (&Writer{}).writeFileAtomically(p, []byte("new"))

		// Assert
		require.ErrorContains(t, err, "write:")
		b, readErr := os.ReadFile(p)
		require.NoError(t, readErr)
		assert.Equal(t, "old", string(b))
		entries, readErr := os.ReadDir(dir)
		require.NoError(t, readErr)
		for _, e := range entries {
			assert.NotContains(t, e.Name(), ".tmp-")
		}
	})

	t.Run("the parent is made", func(t *testing.T) {
		// Arrange
		p := filepath.Join(t.TempDir(), "feature", "scenario", "bdd.txt")

		// Act
		err := (&Writer{}).writeFileAtomically(p, []byte("content"))

		// Assert
		require.NoError(t, err)
		b, readErr := os.ReadFile(p)
		require.NoError(t, readErr)
		assert.Equal(t, "content", string(b))
	})
}

// Rewrites p n times, alternating contents, and returns every read of p made meanwhile.
func readWhileWriting(t *testing.T, p string, contents []string, n int) []string {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		for i := range n {
			if err := (&Writer{}).writeFileAtomically(p, []byte(contents[i%len(contents)])); err != nil {
				done <- err
				return
			}
		}
		close(done)
	}()
	var reads []string
	for {
		select {
		case err := <-done:
			require.NoError(t, err)
			return reads
		default:
			b, err := os.ReadFile(p)
			require.NoError(t, err)
			reads = append(reads, string(b))
		}
	}
}
