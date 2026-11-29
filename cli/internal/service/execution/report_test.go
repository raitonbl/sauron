package execution

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alitto/pond/v2"
	gherkin "github.com/cucumber/gherkin/go/v42"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/fs/dir"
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
	errPipeline     = errors.New("gitlab: pipeline 123: failed\njob deploy: exit 1")
)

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

// acceptingFiles opens and closes every trace's files it is asked to.
func acceptingFiles() *MockBasedTelemetryFileRouter {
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

// newReportService is the execution service on runner, with reportConfig's secrets.
func newReportService(runner suiteRunner) service.Runner {
	discovery, parser := realDiscovery()
	return &executionService{parser: parser, discovery: discovery, runner: runner, plugins: noPlugins(), cfg: reportConfig(), mask: config.NewSecretMask(reportConfig()), router: acceptingFiles(), scenarios: pond.NewPool(testRoot), suites: pond.NewPool(0)}
}

// finishAfter runs before, then publishes, as the suite, that each of its scenarios
// finished as result says.
func finishAfter(before func(), result service.ScenarioResult) func(mock.Arguments) {
	return func(args mock.Arguments) {
		before()
		s := args.Get(1).(suite)
		for _, f := range s.Features {
			for _, p := range f.Pickles {
				result.Scenario = service.Scenario{Source: f.Source, Pickle: p}
				s.Publish(service.ScenarioFinishedEvent{Result: result, At: time.Now()})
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
			setup: func(*MockBasedSuiteRunner) {}, wantErr: dir.ErrNotDirectory, wantMsg: "execution: report: not a directory",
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
			bus, events := recordingBus()
			reportDir := filepath.Join(dir, filepath.FromSlash(tt.reportDir))
			plan := service.ExecutionPlan{Path: filepath.Join(dir, "deploy.feature"), ReportDir: reportDir, Events: bus}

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
			// The suite waits until the report's subscriber has written the run's start; from then on,
			// nothing under locked can be written.
			lockReport := func() {
				assert.Eventually(t, func() bool {
					started, _ := filepath.Glob(filepath.Join(reportDir, "*", "*", "bdd.txt"))
					return len(started) > 0
				}, 5*time.Second, time.Millisecond)
				_ = os.Chmod(locked, 0o000)
			}
			exec := &MockBasedSuiteRunner{}
			exec.On("Run", mock.Anything, mock.Anything).Run(finishAfter(lockReport, tt.result)).Return(nil).Once()
			bus, events := recordingBus()
			plan := service.ExecutionPlan{Path: filepath.Join(dir, "deploy.feature"), ReportDir: reportDir, Events: bus}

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
			var overview struct {
				State service.State `yaml:"state"`
				Error string        `yaml:"error"`
			}
			require.NoError(t, yaml.Unmarshal([]byte(readFile(t, filepath.Join(reportDir, "overview.yaml"))), &overview))
			assert.Equal(t, tt.wantState, overview.State)
			assert.Contains(t, overview.Error, err.Error())
		})
	}
}
