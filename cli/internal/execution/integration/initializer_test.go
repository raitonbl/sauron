package integration

import (
	"cmp"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin"
	builtinmock "github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/integration/service/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	executionservice "github.com/raitonbl/sauron/cli/internal/execution/service"
)

const boundFeature = `Feature: bound
  Scenario: push
    Given the project "{{ .Parameters.project }}"
    When a commit is pushed
    And the workflow is started on the branch with the variables:
      | name | value                    |
      | ref  | {{ .Parameters.branch }} |
    And the workflow is started on the commit
    Then job "build" should exist
    And job "build" should take at most {{ .Parameters.limit }}
`

var runContext = runtime.RunContext{Parameters: map[string]string{"project": "group/x", "branch": "main", "limit": "5m"}}

func refFilledFromParameters(vs []service.Variable) bool {
	return len(vs) == 1 && vs[0] == service.Variable{Name: "ref", Value: "main"}
}

func cannotBeCanceled(ctx context.Context) bool {
	return ctx.Done() == nil
}

const failingFeature = `Feature: failing
  Scenario: push
    Given the project "group/x"
`

func TestNewScenarioInitializer(t *testing.T) {
	enabled := config.Configuration{Execution: config.Execution{PostExecutionCleanup: config.Cleanup{Enabled: true}}}
	tests := []struct {
		name       string
		cfg        config.Configuration
		feature    string
		plugins    func(t *testing.T, types runtime.ParameterTypes) []sentenceSource
		setup      func() builtin.Driver
		wantStatus int
	}{
		{
			name:    "a repository and an engine, cleaned up after the scenario",
			cfg:     enabled,
			feature: boundFeature,
			setup: func() builtin.Driver {
				repo := &servicemock.MockBasedRepository{}
				repo.On("Project", mock.Anything, "group/x").Return(nil, nil).Once()
				repo.On("CommitIsPushed", mock.Anything).Return(nil, nil).Once()
				engine := &servicemock.MockBasedEngine{}
				engine.On("WorkflowIsStartedOnBranch", mock.Anything, mock.MatchedBy(refFilledFromParameters)).Return(nil, nil).Once()
				engine.On("WorkflowIsStartedOnCommit", mock.Anything, []service.Variable(nil)).Return(nil, nil).Once()
				engine.On("JobShouldExist", mock.Anything, "build").Return(nil).Once()
				engine.On("JobShouldTakeAtMost", mock.Anything, "build", 5*time.Minute).Return(nil).Once()
				c := &MockBasedCleaner{}
				c.On("Cleanup", mock.MatchedBy(cannotBeCanceled), lifecycle.UndoOptions{MergeRequests: true}).Return(nil).Once()
				return driverOf(repo, engine, c)
			},
		},
		{
			name:    "the repository's CI, cleaned up without the merge requests when cleanup is off",
			feature: boundFeature,
			setup: func() builtin.Driver {
				repo := &servicemock.MockBasedRepository{}
				repo.On("Project", mock.Anything, "group/x").Return(nil, nil).Once()
				repo.On("CommitIsPushed", mock.Anything).Return(nil, nil).Once()
				git := &servicemock.MockBasedGitEngine{}
				git.On("WorkflowIsStartedOnBranch", mock.Anything, mock.MatchedBy(refFilledFromParameters)).Return(nil, nil).Once()
				git.On("WorkflowIsStartedOnCommit", mock.Anything, []service.Variable(nil)).Return(nil, nil).Once()
				git.On("JobShouldExist", mock.Anything, "build").Return(nil).Once()
				git.On("JobShouldTakeAtMost", mock.Anything, "build", 5*time.Minute).Return(nil).Once()
				c := &MockBasedCleaner{}
				c.On("Cleanup", mock.MatchedBy(cannotBeCanceled), lifecycle.UndoOptions{}).Return(nil).Once()
				return driverOf(repo, git, c)
			},
		},
		{
			name:    "a failed scenario is cleaned up too",
			cfg:     enabled,
			feature: failingFeature,
			setup: func() builtin.Driver {
				repo := &servicemock.MockBasedRepository{}
				repo.On("Project", mock.Anything, "group/x").Return(nil, errBoom).Once()
				c := &MockBasedCleaner{}
				c.On("Cleanup", mock.MatchedBy(cannotBeCanceled), lifecycle.UndoOptions{MergeRequests: true}).Return(nil).Once()
				return driverOf(repo, &servicemock.MockBasedEngine{}, c)
			},
			wantStatus: 1,
		},
		{
			name:    "a cleanup that fails fails the scenario",
			cfg:     enabled,
			feature: boundFeature,
			setup: func() builtin.Driver {
				repo := &servicemock.MockBasedRepository{}
				repo.On("Project", mock.Anything, "group/x").Return(nil, nil).Once()
				repo.On("CommitIsPushed", mock.Anything).Return(nil, nil).Once()
				engine := &servicemock.MockBasedEngine{}
				engine.On("WorkflowIsStartedOnBranch", mock.Anything, mock.Anything).Return(nil, nil).Once()
				engine.On("WorkflowIsStartedOnCommit", mock.Anything, mock.Anything).Return(nil, nil).Once()
				engine.On("JobShouldExist", mock.Anything, "build").Return(nil).Once()
				engine.On("JobShouldTakeAtMost", mock.Anything, "build", mock.Anything).Return(nil).Once()
				c := &MockBasedCleaner{}
				c.On("Cleanup", mock.Anything, mock.Anything).Return(errBoom).Once()
				return driverOf(repo, engine, c)
			},
			wantStatus: 1,
		},
		{
			name:    "a sentence that cannot bind fails the scenario before its first step",
			feature: boundFeature,
			plugins: func(t *testing.T, types runtime.ParameterTypes) []sentenceSource {
				takesNothing := func(ScenarioScope) runtime.Invoker {
					return runtime.Method(func(context.Context) error { return nil })
				}
				return []sentenceSource{sourceOf(t, declared(t, types, "misfit", takesNothing, `the misfit holds "{string}"`), nil)}
			},
			setup: func() builtin.Driver {
				c := &MockBasedCleaner{}
				c.On("Cleanup", mock.MatchedBy(cannotBeCanceled), lifecycle.UndoOptions{}).Return(nil).Once()
				return driverOf(&servicemock.MockBasedRepository{}, &servicemock.MockBasedEngine{}, c)
			},
			wantStatus: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			driver := tt.setup()
			var toolkits []toolkitCall
			sources := []sentenceSource{coreSource{}}
			if tt.plugins != nil {
				sources = append(sources, tt.plugins(t, typesOf(t, tt.cfg))...)
			}
			featureDir := t.TempDir()

			// Act
			status := runFeature(t.Context(), loaded(t, tt.cfg, sources...), tt.cfg, driver, recordToolkits(&toolkits, cleansUp(nil)), fixedFeatureDir(featureDir), ignoreActivity, tt.feature)

			// Assert
			assert.Equal(t, tt.wantStatus, status)
			require.Len(t, toolkits, 1, "a toolkit per scenario")
			assert.Equal(t, driver, toolkits[0].source, "the driver is the toolkit's artifact source")
			toolkits[0].tk.AssertExpectations(t)
			mock.AssertExpectationsForObjects(t, embeddedMocksOf(driver)...)
			entries, err := os.ReadDir(featureDir)
			require.NoError(t, err)
			assert.Empty(t, entries, "the scenario's folder is removed, whatever its outcome")
		})
	}
}

func TestNewScenarioInitializerScenarioDir(t *testing.T) {
	t.Run("the folder outlives the driver's cleanup", func(t *testing.T) {
		// Arrange
		featureDir := t.TempDir()
		var during []os.DirEntry
		c := &MockBasedCleaner{}
		c.On("Cleanup", mock.Anything, mock.Anything).Run(func(mock.Arguments) {
			during, _ = os.ReadDir(featureDir)
		}).Return(nil).Once()
		repo := &servicemock.MockBasedRepository{}
		repo.On("Project", mock.Anything, "group/x").Return(nil, nil).Once()
		driver := driverOf(repo, &servicemock.MockBasedEngine{}, c)

		// Act
		status := runScenario(t, fixedFeatureDir(featureDir), driver, failingFeature)

		// Assert
		assert.Equal(t, 0, status)
		require.Len(t, during, 1)
		assert.True(t, strings.HasPrefix(during[0].Name(), "scenario-"), during[0].Name())
		entries, err := os.ReadDir(featureDir)
		require.NoError(t, err)
		assert.Empty(t, entries)
	})

	t.Run("the folder is made in the folder of the scenario's feature file", func(t *testing.T) {
		// Arrange
		featureDir := t.TempDir()
		var uris []string
		dir := func(uri string) (string, error) {
			uris = append(uris, uri)
			return featureDir, nil
		}
		c := &MockBasedCleaner{}
		c.On("Cleanup", mock.Anything, mock.Anything).Return(nil).Once()
		repo := &servicemock.MockBasedRepository{}
		repo.On("Project", mock.Anything, "group/x").Return(nil, nil).Once()

		// Act
		status := runScenario(t, dir, driverOf(repo, &servicemock.MockBasedEngine{}, c), failingFeature)

		// Assert
		assert.Equal(t, 0, status)
		assert.Equal(t, []string{featurePath}, uris, "the feature file's folder is asked for by the scenario's uri")
	})
}

func TestNewScenarioInitializerScenarioDirFails(t *testing.T) {
	tests := []struct {
		name string
		dir  func(t *testing.T) executionservice.FeatureWorkDirFunc
	}{
		{
			name: "a folder that cannot be made fails the scenario",
			dir: func(t *testing.T) executionservice.FeatureWorkDirFunc {
				return fixedFeatureDir(filepath.Join(t.TempDir(), "missing"))
			},
		},
		{
			name: "a feature file's folder that cannot be had fails the scenario",
			dir: func(*testing.T) executionservice.FeatureWorkDirFunc {
				return func(string) (string, error) { return "", errBoom }
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := &MockBasedCleaner{}
			c.On("Cleanup", mock.Anything, mock.Anything).Return(nil).Maybe()
			driver := driverOf(&servicemock.MockBasedRepository{}, &servicemock.MockBasedEngine{}, c)

			// Act
			status := runScenario(t, tt.dir(t), driver, failingFeature)

			// Assert
			assert.Equal(t, 1, status)
		})
	}
}

func TestRemoveScenarioDir(t *testing.T) {
	tests := []struct {
		name    string
		dir     func(t *testing.T) string
		wantErr error
		wantMsg string
	}{
		{
			name: "a scenario without a folder removes nothing",
			dir:  func(*testing.T) string { return "" },
		},
		{
			name: "the folder is removed with what it holds",
			dir: func(t *testing.T) string {
				dir := filepath.Join(t.TempDir(), "scenario-1")
				require.NoError(t, os.MkdirAll(filepath.Join(dir, "nested"), 0o750))
				return dir
			},
		},
		{
			name:    "a folder that cannot be removed fails the scenario",
			dir:     func(*testing.T) string { return "missing/." },
			wantErr: syscall.EINVAL,
			wantMsg: "integration: remove scenario dir: RemoveAll missing/.: invalid argument",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			shared := runtime.NewState()
			dir := tt.dir(t)
			shared.SetDir(dir)

			// Act
			_, err := removeScenarioDir(shared)(t.Context(), &godog.Scenario{}, nil)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.NoDirExists(t, dir)
		})
	}
}

func TestNewScenarioInitializerToolkit(t *testing.T) {
	// Arrange
	const twoScenarios = failingFeature + `
  Scenario: again
    Given the project "group/x"
`
	repo := &servicemock.MockBasedRepository{}
	repo.On("Project", mock.Anything, "group/x").Return(nil, nil)
	c := &MockBasedCleaner{}
	c.On("Cleanup", mock.Anything, mock.Anything).Return(nil)
	driver := driverOf(repo, &servicemock.MockBasedEngine{}, c)
	var toolkits []toolkitCall

	// Act
	status := runFeature(t.Context(), loaded(t, config.Configuration{}, coreSource{}), config.Configuration{}, driver, recordToolkits(&toolkits, cleansUp(nil)), fixedFeatureDir(t.TempDir()), ignoreActivity, twoScenarios)

	// Assert
	assert.Equal(t, 0, status)
	require.Len(t, toolkits, 2, "a workspace and a toolkit per scenario, on its State and its driver")
	assert.NotSame(t, toolkits[0].ws, toolkits[1].ws)
	assert.NotSame(t, toolkits[0].files, toolkits[1].files)
	for _, k := range toolkits {
		assert.Same(t, k.files, k.values, "the scenario's State holds its files and values")
		assert.Equal(t, driver, k.source)
		k.tk.AssertExpectations(t)
	}
}

func TestNewScenarioInitializerToolkitCleanup(t *testing.T) {
	const waiting = `Feature: waiting
  Scenario: an image
    Then the image "registry.local/app:1.0.0" should exist
`
	tests := []struct {
		name       string
		feature    string
		timeout    time.Duration
		setup      func(tk *builtinmock.MockBasedToolkit)
		wantStatus int
	}{
		{
			name:    "after a scenario that passed",
			feature: waiting,
			setup: func(tk *builtinmock.MockBasedToolkit) {
				tk.MockBasedImages.On("ImageShouldExist", mock.Anything, "registry.local/app:1.0.0").Return(nil).Once()
				cleansUp(nil)(tk)
			},
		},
		{
			name:       "after a scenario that failed",
			feature:    failingFeature,
			setup:      cleansUp(nil),
			wantStatus: 1,
		},
		{
			name:    "after a scenario that ran out of time",
			feature: waiting,
			timeout: 10 * time.Millisecond,
			setup: func(tk *builtinmock.MockBasedToolkit) {
				tk.MockBasedImages.On("ImageShouldExist", mock.Anything, "registry.local/app:1.0.0").Run(func(args mock.Arguments) {
					<-args.Get(0).(context.Context).Done() //nolint:forcetypeassert // a sentence takes its ctx first
				}).Return(context.DeadlineExceeded).Once()
				cleansUp(nil)(tk)
			},
			wantStatus: 1,
		},
		{
			name:    "a cleanup that fails fails the scenario",
			feature: waiting,
			setup: func(tk *builtinmock.MockBasedToolkit) {
				tk.MockBasedImages.On("ImageShouldExist", mock.Anything, "registry.local/app:1.0.0").Return(nil).Once()
				cleansUp(errBoom)(tk)
			},
			wantStatus: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			repo := &servicemock.MockBasedRepository{}
			repo.On("Project", mock.Anything, "group/x").Return(nil, errBoom).Maybe()
			c := &MockBasedCleaner{}
			c.On("Cleanup", mock.Anything, mock.Anything).Return(nil).Once()
			driver := driverOf(repo, &servicemock.MockBasedEngine{}, c)
			var toolkits []toolkitCall
			ctx := t.Context()
			if tt.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.timeout)
				defer cancel()
			}

			// Act
			status := runFeature(ctx, loaded(t, config.Configuration{}, coreSource{}), config.Configuration{}, driver, recordToolkits(&toolkits, tt.setup), fixedFeatureDir(t.TempDir()), ignoreActivity, tt.feature)

			// Assert
			assert.Equal(t, tt.wantStatus, status)
			require.Len(t, toolkits, 1)
			toolkits[0].tk.AssertExpectations(t)
			c.AssertExpectations(t)
		})
	}
}

var (
	pushedAt = time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	openedAt = time.Date(2026, 11, 25, 10, 5, 0, 0, time.UTC)
)

const mergeRequestURL = "https://gitlab.local/group/x/-/merge_requests/42"

// Its sentences write the State as the repository and engines do; the last records a run and fails.
func activitySource(t *testing.T, types runtime.ParameterTypes) sentenceSource {
	t.Helper()
	editRef := func(edit func(ref *step.GitRef, value string)) func(ScenarioScope) runtime.Invoker {
		return func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(func(_ context.Context, value string) error {
				ref, _ := s.State.GitRef()
				edit(&ref, value)
				return s.State.SetGitRef(ref)
			})
		}
	}
	run := func(err error) func(ScenarioScope) runtime.Invoker {
		return func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(func(_ context.Context, id string) error {
				if werr := s.State.SetWorkflow(step.Workflow{ID: id, URL: "https://ci.local/runs/" + id}); werr != nil {
					return werr
				}
				return err
			})
		}
	}
	nothing := func(ScenarioScope) runtime.Invoker {
		return runtime.Method(func(context.Context) error { return nil })
	}
	return sourceOf(t, slices.Concat(
		declared(t, types, "activity", nothing, "nothing changes"),
		declared(t, types, "activity", editRef(func(ref *step.GitRef, branch string) { ref.Branch = branch }), `the branch "{string}" is made`),
		declared(t, types, "activity", editRef(func(ref *step.GitRef, sha string) {
			ref.SHA, ref.Event, ref.At = sha, step.EventPush, pushedAt
		}), `the commit "{string}" is pushed`),
		declared(t, types, "activity", func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(func(_ context.Context, sha string) error {
				if err := s.State.SetCommit(sha, "https://git.local/commit/"+sha); err != nil {
					return err
				}
				return s.State.SetGitRef(step.GitRef{SHA: sha, Event: step.EventPush, At: pushedAt})
			})
		}, `Sauron pushes the commit "{string}"`),
		declared(t, types, "activity", editRef(func(ref *step.GitRef, url string) {
			ref.MergeRequest, ref.Event, ref.At = step.MergeRequest{ID: 42, URL: url}, step.EventMergeRequest, openedAt
		}), `the merge request "{string}" is opened`),
		declared(t, types, "activity", run(nil), `the run "{string}" is found`),
		declared(t, types, "activity", run(errBoom), `the run "{string}" is started and the step fails`),
	), nil)
}

type activityReport struct {
	scenario string
	activity model.EngineActivity
}

func recordActivity(reports *[]activityReport) executionservice.ActivityReporter {
	var mu sync.Mutex
	return func(p *godog.Scenario, activity model.EngineActivity) {
		mu.Lock()
		defer mu.Unlock()
		*reports = append(*reports, activityReport{scenario: p.Name, activity: activity})
	}
}

func runs(ids ...string) []model.WorkflowRun {
	out := make([]model.WorkflowRun, 0, len(ids))
	for _, id := range ids {
		out = append(out, model.WorkflowRun{ID: id, URL: "https://ci.local/runs/" + id})
	}
	return out
}

func TestNewScenarioInitializerReportsActivity(t *testing.T) {
	tests := []struct {
		name        string
		feature     string
		dir         func(t *testing.T) executionservice.FeatureWorkDirFunc
		wantStatus  int
		wantReports []activityReport
	}{
		{
			name:    "steps that change nothing report nothing",
			feature: "Feature: f\n  Scenario: s\n    Given nothing changes\n    And nothing changes\n",
		},
		{
			name: "a branch, then a commit with a push: one report per changing step, each with everything so far",
			feature: "Feature: f\n  Scenario: s\n    Given the branch \"sauron/a\" is made\n    And nothing changes\n" +
				"    When the commit \"9fceb02\" is pushed\n",
			wantReports: []activityReport{
				{scenario: "s", activity: model.EngineActivity{Branch: "sauron/a"}},
				{scenario: "s", activity: model.EngineActivity{Branch: "sauron/a", Commit: "9fceb02", GitEvent: "push", GitEventAt: pushedAt}},
			},
		},
		{
			name: "the commit Sauron made: its message's first line and its URL, which another commit does not carry",
			feature: "Feature: f\n  Scenario: s\n    Given Sauron pushes the commit \"9fceb02\"\n" +
				"    When the commit \"a1b2c3d\" is pushed\n",
			wantReports: []activityReport{
				{scenario: "s", activity: model.EngineActivity{Commit: "9fceb02", CommitMessage: "test(sauron): a change", CommitURL: "https://git.local/commit/9fceb02", GitEvent: "push", GitEventAt: pushedAt}},
				{scenario: "s", activity: model.EngineActivity{Commit: "a1b2c3d", GitEvent: "push", GitEventAt: pushedAt}},
			},
		},
		{
			name:    "a merge request: its id and URL",
			feature: "Feature: f\n  Scenario: s\n    Given the merge request \"" + mergeRequestURL + "\" is opened\n",
			wantReports: []activityReport{
				{scenario: "s", activity: model.EngineActivity{MergeRequestID: 42, MergeRequestURL: mergeRequestURL, GitEvent: "merge_request", GitEventAt: openedAt}},
			},
		},
		{
			name: "runs A, B, then A found again: A, then A and B, and no third report",
			feature: "Feature: f\n  Scenario: s\n    Given the run \"A\" is found\n    And the run \"B\" is found\n" +
				"    And the run \"A\" is found\n",
			wantReports: []activityReport{
				{scenario: "s", activity: model.EngineActivity{Workflows: runs("A")}},
				{scenario: "s", activity: model.EngineActivity{Workflows: runs("A", "B")}},
			},
		},
		{
			name:       "a step that records a run and then fails still reports it",
			feature:    "Feature: f\n  Scenario: s\n    Given the run \"A\" is started and the step fails\n    Then nothing changes\n",
			wantStatus: 1,
			wantReports: []activityReport{
				{scenario: "s", activity: model.EngineActivity{Workflows: runs("A")}},
			},
		},
		{
			name: "two scenarios: each report names its own and carries nothing of the other",
			feature: "Feature: f\n" +
				"  Scenario: one\n    Given the branch \"sauron/one\" is made\n    And the run \"A\" is found\n" +
				"  Scenario: two\n    Given the run \"B\" is found\n",
			wantReports: []activityReport{
				{scenario: "one", activity: model.EngineActivity{Branch: "sauron/one"}},
				{scenario: "one", activity: model.EngineActivity{Branch: "sauron/one", Workflows: runs("A")}},
				{scenario: "two", activity: model.EngineActivity{Workflows: runs("B")}},
			},
		},
		{
			name:    "a scenario whose setup failed runs no step, so it reports nothing",
			feature: "Feature: f\n  Scenario: s\n    Given the branch \"sauron/a\" is made\n",
			dir: func(*testing.T) executionservice.FeatureWorkDirFunc {
				return func(string) (string, error) { return "", errBoom }
			},
			wantStatus: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{Repository: config.Repository{CommitMessage: "test(sauron): a change\n\nMade by {{ .Execution.Name }}."}}
			catalog := loaded(t, cfg, coreSource{}, activitySource(t, typesOf(t, cfg)))
			driver := driverOf(&servicemock.MockBasedRepository{}, &servicemock.MockBasedEngine{}, idleCleaner())
			var toolkits []toolkitCall
			dir := fixedFeatureDir(t.TempDir())
			if tt.dir != nil {
				dir = tt.dir(t)
			}
			var reports []activityReport

			// Act
			status := runFeature(t.Context(), catalog, cfg, driver, recordToolkits(&toolkits, cleansUp(nil)), dir, recordActivity(&reports), tt.feature)

			// Assert
			assert.Equal(t, tt.wantStatus, status)
			assert.Equal(t, tt.wantReports, reports)
		})
	}
}

// The step passes only once the report came.
func TestNewScenarioInitializerReportsActivityWhileAStepRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		cfg := config.Configuration{}
		reported := make(chan struct{})
		var (
			once    sync.Once
			reports []activityReport
		)
		record := recordActivity(&reports)
		report := func(p *godog.Scenario, activity model.EngineActivity) {
			record(p, activity)
			once.Do(func() { close(reported) })
		}
		awaits := func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(func(_ context.Context, id string) error {
				if err := s.State.SetWorkflow(step.Workflow{ID: id, URL: "https://ci.local/runs/" + id}); err != nil {
					return err
				}
				select {
				case <-reported:
					return nil
				case <-time.After(time.Hour):
					return errBoom
				}
			})
		}
		types := typesOf(t, cfg)
		catalog := loaded(t, cfg, coreSource{}, sourceOf(t, declared(t, types, "activity", awaits, `the run "{string}" is found and awaited`), nil))
		driver := driverOf(&servicemock.MockBasedRepository{}, &servicemock.MockBasedEngine{}, idleCleaner())
		var toolkits []toolkitCall

		// Act
		status := runFeature(t.Context(), catalog, cfg, driver, recordToolkits(&toolkits, cleansUp(nil)), fixedFeatureDir(t.TempDir()), report,
			"Feature: f\n  Scenario: s\n    Then the run \"A\" is found and awaited\n")

		// Assert
		assert.Equal(t, 0, status)
		assert.Equal(t, []activityReport{{scenario: "s", activity: model.EngineActivity{Workflows: runs("A")}}}, reports)
	})
}

type toolkitCall struct {
	ws     *workspace.Workspace
	files  service.FileState
	values service.ValueState
	source service.ArtifactSource
	tk     *builtinmock.MockBasedToolkit
}

func recordToolkits(calls *[]toolkitCall, setup func(tk *builtinmock.MockBasedToolkit)) builtin.ToolkitFactory {
	return func(ws *workspace.Workspace, files service.FileState, values service.ValueState, source service.ArtifactSource) builtin.Toolkit {
		tk := &builtinmock.MockBasedToolkit{}
		setup(tk)
		*calls = append(*calls, toolkitCall{ws, files, values, source, tk})
		return tk
	}
}

func cleansUp(err error) func(tk *builtinmock.MockBasedToolkit) {
	return func(tk *builtinmock.MockBasedToolkit) {
		tk.On("Cleanup", mock.MatchedBy(cannotBeCanceled)).Return(err).Once()
	}
}

func fixedFeatureDir(dir string) executionservice.FeatureWorkDirFunc {
	return func(string) (string, error) { return dir, nil }
}

func runScenario(t *testing.T, dir executionservice.FeatureWorkDirFunc, driver builtin.Driver, feature string) int {
	t.Helper()
	var toolkits []toolkitCall
	cfg := config.Configuration{}
	return runFeature(t.Context(), loaded(t, cfg, coreSource{}), cfg, driver, recordToolkits(&toolkits, cleansUp(nil)), dir, ignoreActivity, feature)
}

func ignoreActivity(*godog.Scenario, model.EngineActivity) {}

const featurePath = "a.feature"

func runFeature(
	ctx context.Context, catalog *sentenceCatalog, cfg config.Configuration, driver builtin.Driver, tools builtin.ToolkitFactory,
	dir executionservice.FeatureWorkDirFunc, report executionservice.ActivityReporter, contents string,
) int {
	drivers := func(service.CIState) builtin.Driver { return driver }
	// The loader's default always gives one; an empty message fails the scenario.
	cfg.Repository.CommitMessage = cmp.Or(cfg.Repository.CommitMessage, "test(sauron): a change")
	suite := godog.TestSuite{
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			newScenarioInitializer(zap.NewNop(), catalog, drivers, tools, runContext, cfg)(dir, report, sc)
		},
		Options: &godog.Options{
			DefaultContext:  ctx,
			Strict:          true,
			Format:          "progress",
			Output:          io.Discard,
			FeatureContents: []godog.Feature{{Name: featurePath, Contents: []byte(contents)}},
			FS:              fstest.MapFS{},
		},
	}
	return suite.Run()
}

func embeddedMocksOf(driver builtin.Driver) []any {
	v := reflect.ValueOf(driver)
	parts := make([]any, v.NumField())
	for i := range parts {
		parts[i] = v.Field(i).Interface()
	}
	return parts
}

func TestRenderCommitMessage(t *testing.T) {
	id := model.ScenarioIdentity{ExecutionID: "01JDZ8AAAAAAAAAAAAAAAAAAAA", ExecutionName: "nightly", Project: "smoke", Feature: "Release", Scenario: "Deploy"}
	tests := []struct {
		name     string
		template string
		want     string
		wantMsg  string
	}{
		{
			name:     "every field the template may name",
			template: "{{ .Execution.Name }} {{ .Execution.ID }} {{ .Project }}/{{ .Feature.Name }}/{{ .Scenario.Name | lower }}",
			want:     "nightly 01JDZ8AAAAAAAAAAAAAAAAAAAA smoke/Release/deploy",
		},
		{
			name:     "a field it may not name fails the scenario",
			template: "{{ .Parameters.env }}",
			wantMsg:  `integration: commit message: runtime: dynamic value "{{ .Parameters.env }}": .Parameters.env: map has no entry for key "Parameters"`,
		},
		{
			name:     "a message of only spaces fails the scenario",
			template: "{{ .Feature.Name | trunc 0 }} ",
			wantMsg:  "integration: commit message: renders empty",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			state := runtime.NewState()
			ctx := model.WithScenarioIdentity(t.Context(), id)

			// Act
			_, err := renderCommitMessage(tt.template, state)(ctx, &godog.Scenario{})

			// Assert
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, state.CommitMessage())
		})
	}
}

func TestFillScenarioParameters(t *testing.T) {
	rc := runtime.RunContext{
		Parameters:       map[string]string{"env": "local"},
		PresetParameters: map[string]map[string]string{"dev": {"env": "dev"}, "staging": {"env": "staging"}},
	}
	tests := []struct {
		name string
		tags []string
		want map[string]string
	}{
		{name: "no preset reads the run's values", tags: []string{"@smoke"}, want: map[string]string{"env": "local"}},
		{name: "a preset reads its own", tags: []string{"@sauron_preset_dev"}, want: map[string]string{"env": "dev"}},
		{name: "the nearest tag wins", tags: []string{"@sauron_preset_dev", "@sauron_preset_staging"}, want: map[string]string{"env": "staging"}},
		{name: "a tag that names no preset reads the run's values", tags: []string{"@sauron_preset_qa"}, want: map[string]string{"env": "local"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			p := &godog.Scenario{}
			for _, tag := range tt.tags {
				p.Tags = append(p.Tags, &messages.PickleTag{Name: tag})
			}
			parameters := map[string]string{}

			// Act
			_, err := fillScenarioParameters(rc, parameters)(t.Context(), p)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, parameters)
		})
	}
}
