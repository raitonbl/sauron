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
	"github.com/oklog/ulid/v2"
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
	// The configuration's secrets, which no report file may hold, and a parameter, which is
	// not one.
	reportToken          = "glpat-s3cr3t-token"
	reportPluginPassword = "plugin-s3cr3t"
	reportParameterName  = "release_token"
	reportParameterValue = "p4ram-value"
)

var (
	reportBuildInfo = config.BuildInfo{Name: "sauron", Version: "1.4.0", Hash: "abc1234"}
	reportEpoch     = time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)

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

// godogFeature parses content as the feature file at path, as service/discovery does: each
// scenario in the group of its group tag, each step with its keyword as written.
func godogFeature(t *testing.T, path, content string) service.Feature {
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

// plannedFeature parses content as the feature file at path, as the run does, then names it by
// path and gives it and its scenarios ids: fixed ULIDs, so the report files can be compared.
func plannedFeature(t *testing.T, path, content, id string, scenarioIDs ...string) service.Feature {
	t.Helper()
	f := newFeature(t, path, content)
	require.Len(t, f.Pickles, len(scenarioIDs))
	f.ID, f.Source = id, service.Source{Path: path}
	groups := map[string]string{}
	for i, p := range f.Pickles {
		if g, ok := f.Groups[p.Id]; ok {
			groups[scenarioIDs[i]] = g
		}
		p.Id = scenarioIDs[i]
	}
	f.Groups = groups
	return f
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

// reportRun is the features of the report tests as the run plans them, and their scenarios as
// the suite runner reports them: godog parses the files again, with ids of its own.
type reportRun struct {
	features                 []service.Feature
	deploy, health, stepless service.Scenario
}

func newReportRun(t *testing.T) reportRun {
	t.Helper()
	deploy := godogFeature(t, "deploy.feature", reportDeployFeature)
	smoke := godogFeature(t, "smoke.feature", reportSmokeFeature)
	return reportRun{
		features: []service.Feature{
			plannedFeature(t, "deploy.feature", reportDeployFeature, reportDeployID, reportDeployScenario),
			plannedFeature(t, "smoke.feature", reportSmokeFeature, reportSmokeID, reportHealthScenario, reportStepless),
		},
		deploy:   service.Scenario{Source: deploy.Source, Pickle: deploy.Pickles[0]},
		health:   service.Scenario{Source: smoke.Source, Pickle: smoke.Pickles[0]},
		stepless: service.Scenario{Source: smoke.Source, Pickle: smoke.Pickles[1]},
	}
}

func (r reportRun) started() service.RunStarted {
	features, planned := plannedOf(r.features)
	return service.RunStarted{RunID: reportRunID, Name: reportRunName, Path: reportRunPath, At: reportEpoch, Features: features, Scenarios: planned}
}

// reportSpanID is the span id of a step at index: step 4's is 7a1f0c22d4e5b6a7.
func reportSpanID(index int) string {
	return fmt.Sprintf("7a1f0c22d4e5b6%02x", 0xa3+index)
}

// step is the StepStarted of s's step index at start, and its StepFinished took later.
func step(s service.Scenario, index int, start, took time.Duration, status service.StepStatus, err error) []service.Event {
	return []service.Event{
		service.StepStarted{Scenario: s, Index: index, SpanID: reportSpanID(index), At: reportAt(start)},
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
		"cancelled": slices.Concat([]service.Event{r.started(), started}, passedSteps(s, 0, 2),
			[]service.Event{service.StepStarted{Scenario: s, Index: 2, SpanID: reportSpanID(2), At: reportAt(5 * sec)}},
			[]service.Event{service.RunCancelling{At: reportAt(5*sec + 500*time.Millisecond)}},
			[]service.Event{service.StepFinished{Scenario: s, Index: 2, Status: service.StepStatusCancelled, Err: context.Canceled, At: reportAt(5*sec + 600*time.Millisecond)}},
			step(s, 3, 6*sec, 0, service.StepStatusSkipped, nil), step(s, 4, 6*sec, 0, service.StepStatusSkipped, nil),
			step(s, 5, 6*sec, 0, service.StepStatusSkipped, nil),
			[]service.Event{finished(s, 7*sec, service.ScenarioResult{
				Outcome: service.OutcomeCancelled, Step: 3, StepStatus: service.StepStatusCancelled, Duration: 6 * sec, Err: context.Canceled,
			})},
		),
		"undefined": slices.Concat([]service.Event{r.started(), started},
			step(s, 0, sec, 0, service.StepStatusErrored, errUndefinedStep),
			step(s, 1, sec, 0, service.StepStatusSkipped, nil), step(s, 2, sec, 0, service.StepStatusSkipped, nil),
			step(s, 3, sec, 0, service.StepStatusSkipped, nil), step(s, 4, sec, 0, service.StepStatusSkipped, nil),
			step(s, 5, sec, 0, service.StepStatusSkipped, nil),
			[]service.Event{finished(s, 2*sec, service.ScenarioResult{
				Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonUndefined, Step: 1, StepStatus: service.StepStatusErrored,
				Duration: sec, Err: errUndefinedStep,
			})},
		),
	}
}

// writeReport notifies a report writer of the run at dir of events, after making the folder
// mkdir in it, and closes it.
func writeReport(t *testing.T, dir, mkdir string, features []service.Feature, events []service.Event, router telemetryFileRouter) error {
	t.Helper()
	w, err := newReportDirectoryWriter(dir, plannedScenariosOf(features), reportBuildInfo, reportConfig(), router)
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

// reportFile is a report file's content and modification time.
type reportFile struct {
	content string
	modTime time.Time
}

// reportFiles is every file under dir, by slash-separated path relative to dir.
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

// indexLineOf is the line of overview.yaml holding id.
func indexLineOf(t *testing.T, overview, id string) string {
	t.Helper()
	for line := range strings.Lines(overview) {
		if strings.Contains(line, "{id: "+id+",") {
			return line
		}
	}
	require.Failf(t, "no index line", "for %s in:\n%s", id, overview)
	return ""
}

// idsOf is every value of a key named id or ending in Id in the YAML document content.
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

// assertEveryScenarioHasItsFiles asserts each scenario's folder holds scenario.yaml and bdd.txt,
// and only the report's root overview.yaml.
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

// assertIDsAreThePlans asserts every id of every YAML file under dir is a ULID of the plan.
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

func TestReportDirectoryWriter(t *testing.T) {
	r := newReportRun(t)
	deploy := r.deployEvents()
	sec := time.Second
	outline := plannedFeature(t, "rows.feature", reportOutlineFeature, reportDeployID, reportDeployScenario, reportHealthScenario)
	outlineFeatures, outlinePlanned := plannedOf([]service.Feature{outline})
	godogOutline := godogFeature(t, "rows.feature", reportOutlineFeature)
	healthRunning := []service.Event{r.started(), service.ScenarioStarted{Scenario: r.health, TraceID: reportTraceID, At: reportAt(sec)}}
	failedDeploy := finished(r.deploy, 13*sec, service.ScenarioResult{Outcome: service.OutcomeFailed, Step: 5, StepStatus: service.StepStatusFailed, Duration: 12 * sec, Err: errPipeline})
	tests := []struct {
		name string
		// features are the run's, r.features when nil.
		features []service.Feature
		// before are notified first, then the report's files are read, then when is notified.
		before, when []service.Event
		mkdir        string
		assert       func(t *testing.T, dir string, before map[string]reportFile)
		wantErr      error
		wantMsg      string
	}{
		{
			name:   "every scenario's files exist from the run's start",
			when:   []service.Event{r.started()},
			assert: assertEveryScenarioHasItsFiles,
		},
		{
			name:   "a step that starts rewrites scenario.yaml",
			before: healthRunning,
			when:   []service.Event{service.StepStarted{Scenario: r.health, Index: 0, SpanID: "461313b1ba33ae35", At: reportAt(2 * sec)}},
			assert: func(t *testing.T, dir string, _ map[string]reportFile) {
				var got scenarioReport
				require.NoError(t, yaml.Unmarshal([]byte(readFile(t, filepath.Join(dir, "smoke", "Answers-on-health", "scenario.yaml"))), &got))
				require.Len(t, got.Step, 2)
				assert.Equal(t, service.StateRunning, got.Step[0].State)
				assert.Equal(t, "461313b1ba33ae35", got.Step[0].SpanID)
			},
		},
		{
			name:   "facts rewrite scenario.yaml only",
			before: append(slices.Clone(healthRunning), service.StepStarted{Scenario: r.health, Index: 0, At: reportAt(2 * sec)}),
			when:   []service.Event{service.ScenarioFactsChanged{Scenario: r.health, Facts: reportFacts(), At: reportAt(3 * sec)}},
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
			before: []service.Event{r.started(), service.ScenarioStarted{Scenario: r.deploy, TraceID: reportTraceID, At: reportAt(sec)}},
			when:   []service.Event{failedDeploy},
			assert: func(t *testing.T, dir string, before map[string]reportFile) {
				was := before["overview.yaml"].content
				assert.Contains(t, indexLineOf(t, was, reportDeployScenario), "state: RUNNING")
				assert.Contains(t, was, "scenarioCount: {WAITING: 2, RUNNING: 1, PASSED: 0, FAILED: 0,")
				now := readFile(t, filepath.Join(dir, "overview.yaml"))
				assert.Contains(t, indexLineOf(t, now, reportDeployScenario), "state: FAILED")
				assert.Contains(t, now, "scenarioCount: {WAITING: 2, RUNNING: 0, PASSED: 0, FAILED: 1,")
			},
		},
		{
			name: "ids are the plan's",
			when: slices.Concat(deploy["failed"], []service.Event{
				service.ScenarioStarted{Scenario: r.health, TraceID: reportTraceID, At: reportAt(sec)},
				service.StepStarted{Scenario: r.health, Index: 0, At: reportAt(sec)},
				finished(r.health, 2*sec, service.ScenarioResult{Outcome: service.OutcomePassed, Duration: sec}),
				service.RunFinished{At: reportAt(14 * sec)},
			}),
			assert: assertIDsAreThePlans,
		},
		{
			name:     "two outline rows with one name",
			features: []service.Feature{outline},
			when: []service.Event{
				service.RunStarted{RunID: reportRunID, At: reportEpoch, Features: outlineFeatures, Scenarios: outlinePlanned},
				service.ScenarioStarted{Scenario: service.Scenario{Source: godogOutline.Source, Pickle: godogOutline.Pickles[1]}, At: reportAt(sec)},
			},
			assert: func(t *testing.T, dir string, _ map[string]reportFile) {
				files := reportFiles(t, dir)
				assert.Contains(t, files, "rows/Row/scenario.yaml")
				assert.Contains(t, files, "rows/Row[2]/scenario.yaml")
				overview := files["overview.yaml"].content
				first, second := indexLineOf(t, overview, reportDeployScenario), indexLineOf(t, overview, reportHealthScenario)
				assert.Contains(t, first, "line: 8, state: WAITING")
				assert.Contains(t, first, "directory: rows/Row}")
				assert.Contains(t, second, "line: 9, state: RUNNING")
				assert.Contains(t, second, "directory: 'rows/Row[2]'}")
			},
		},
		{
			name:   "cancel",
			before: []service.Event{r.started(), service.RunCancelling{At: reportAt(sec)}},
			when:   []service.Event{service.RunFinished{At: reportAt(2 * sec)}},
			assert: func(t *testing.T, dir string, before map[string]reportFile) {
				assert.Regexp(t, `(?m)^state: CANCELLING$`, before["overview.yaml"].content)
				assert.Regexp(t, `(?m)^state: CANCELLED$`, readFile(t, filepath.Join(dir, "overview.yaml")))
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
			name: "an overview.yaml that cannot be written fails the report", when: []service.Event{r.started()}, mkdir: "overview.yaml",
			wantErr: fs.ErrExist, wantMsg: "overview.yaml",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			features := tt.features
			if features == nil {
				features = r.features
			}
			dir := filepath.Join(t.TempDir(), "out")
			w, err := newReportDirectoryWriter(dir, plannedScenariosOf(features), reportBuildInfo, reportConfig(), acceptingRouter())
			require.NoError(t, err)
			require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.FromSlash(tt.mkdir)), 0o755))
			for _, e := range tt.before {
				w.Notify(e)
			}
			before := reportFiles(t, dir)

			// Act
			for _, e := range tt.when {
				w.Notify(e)
			}
			err = w.Close()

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
		locked    string
		wantState service.State
		wantErr   error
		wantMsg   string
	}{
		{name: "a passed scenario stays passed", result: passed, wantErr: fs.ErrPermission, wantMsg: "report"},
		{
			name:    "a failed scenario stays failed, never errored",
			result:  service.ScenarioResult{Outcome: service.OutcomeFailed, Step: 5, StepStatus: service.StepStatusFailed, Err: errPipeline},
			wantErr: fs.ErrPermission, wantMsg: "report",
		},
		{
			name:   "the run's overview, still writable, says the run errored with the write's error",
			result: passed, locked: "deploy", wantState: service.StateErrored,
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
			if tt.wantState == "" {
				return
			}
			var overview executionReport
			require.NoError(t, yaml.Unmarshal([]byte(readFile(t, filepath.Join(reportDir, "overview.yaml"))), &overview))
			assert.Equal(t, tt.wantState, overview.State)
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

func TestWriteFileAtomically(t *testing.T) {
	t.Run("a reader never sees a partial file", func(t *testing.T) {
		// Arrange
		p := filepath.Join(t.TempDir(), "overview.yaml")
		contents := []string{strings.Repeat("a", 64<<10), strings.Repeat("b", 64<<10)}
		require.NoError(t, writeFile(p, []byte(contents[0])))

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
			require.NoError(t, writeFile(p, []byte(strconv.Itoa(i))))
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
		err := writeFile(p, []byte("new"))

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
		err := writeFile(p, []byte("content"))

		// Assert
		require.NoError(t, err)
		b, readErr := os.ReadFile(p)
		require.NoError(t, readErr)
		assert.Equal(t, "content", string(b))
	})
}

// readWhileWriting rewrites p n times, alternating contents, and returns every read of p made
// meanwhile.
func readWhileWriting(t *testing.T, p string, contents []string, n int) []string {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		for i := range n {
			if err := writeFile(p, []byte(contents[i%len(contents)])); err != nil {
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
