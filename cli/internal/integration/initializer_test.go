package integration

import (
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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration/builtin"
	builtinmock "github.com/raitonbl/sauron/cli/internal/integration/builtin/mock"
	"github.com/raitonbl/sauron/cli/internal/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/lifecycle"
	servicemock "github.com/raitonbl/sauron/cli/internal/integration/service/mock"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
	executionservice "github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/plugin-sdk/step"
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

var rc = runtime.RunContext{Parameters: map[string]string{"project": "group/x", "branch": "main", "limit": "5m"}}

func filled(vs []service.Variable) bool {
	return len(vs) == 1 && vs[0] == service.Variable{Name: "ref", Value: "main"}
}

// detached matches the ctx of a cleanup: the scenario's, cut from its cancellation.
func detached(ctx context.Context) bool {
	return ctx.Done() == nil
}

const failingFeature = `Feature: failing
  Scenario: push
    Given the project "group/x"
`

func TestNewInitializer(t *testing.T) {
	enabled := config.Configuration{Execution: config.Execution{PostExecutionCleanup: config.Cleanup{Enabled: true}}}
	tests := []struct {
		name       string
		cfg        config.Configuration
		feature    string
		plugins    func(t *testing.T, types runtime.Types) []Source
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
				engine.On("WorkflowIsStartedOnBranch", mock.Anything, mock.MatchedBy(filled)).Return(nil, nil).Once()
				engine.On("WorkflowIsStartedOnCommit", mock.Anything, []service.Variable(nil)).Return(nil, nil).Once()
				engine.On("JobShouldExist", mock.Anything, "build").Return(nil).Once()
				engine.On("JobShouldTakeAtMost", mock.Anything, "build", 5*time.Minute).Return(nil).Once()
				c := &MockBasedCleaner{}
				c.On("Cleanup", mock.MatchedBy(detached), lifecycle.UndoOptions{MergeRequests: true}).Return(nil).Once()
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
				git.On("WorkflowIsStartedOnBranch", mock.Anything, mock.MatchedBy(filled)).Return(nil, nil).Once()
				git.On("WorkflowIsStartedOnCommit", mock.Anything, []service.Variable(nil)).Return(nil, nil).Once()
				git.On("JobShouldExist", mock.Anything, "build").Return(nil).Once()
				git.On("JobShouldTakeAtMost", mock.Anything, "build", 5*time.Minute).Return(nil).Once()
				c := &MockBasedCleaner{}
				c.On("Cleanup", mock.MatchedBy(detached), lifecycle.UndoOptions{}).Return(nil).Once()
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
				c.On("Cleanup", mock.MatchedBy(detached), lifecycle.UndoOptions{MergeRequests: true}).Return(nil).Once()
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
			plugins: func(t *testing.T, types runtime.Types) []Source {
				takesNothing := func(Scope) runtime.Invoker {
					return runtime.Method(func(context.Context) error { return nil })
				}
				return []Source{sourceOf(t, declared(t, types, "misfit", takesNothing, `the misfit holds "{string}"`), nil)}
			},
			setup: func() builtin.Driver {
				c := &MockBasedCleaner{}
				c.On("Cleanup", mock.MatchedBy(detached), lifecycle.UndoOptions{}).Return(nil).Once()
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
			sources := []Source{coreSource{}}
			if tt.plugins != nil {
				sources = append(sources, tt.plugins(t, typesOf(t, tt.cfg))...)
			}
			featureDir := t.TempDir()

			// Act
			status := runFeature(t.Context(), loaded(t, tt.cfg, sources...), tt.cfg, driver, recordToolkits(&toolkits, cleansUp(nil)), in(featureDir), ignoreActivity, tt.feature)

			// Assert
			assert.Equal(t, tt.wantStatus, status)
			require.Len(t, toolkits, 1, "a toolkit per scenario")
			assert.Equal(t, driver, toolkits[0].source, "the driver is the toolkit's artifact source")
			toolkits[0].tk.AssertExpectations(t)
			mock.AssertExpectationsForObjects(t, partsOf(driver)...)
			entries, err := os.ReadDir(featureDir)
			require.NoError(t, err)
			assert.Empty(t, entries, "the scenario's folder is removed, whatever its outcome")
		})
	}
}

func TestNewInitializerScenarioDir(t *testing.T) {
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
		status := runScenario(t, in(featureDir), driver, failingFeature)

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

func TestNewInitializerScenarioDirFails(t *testing.T) {
	tests := []struct {
		name string
		dir  func(t *testing.T) executionservice.FeatureDir
	}{
		{
			name: "a folder that cannot be made fails the scenario",
			dir:  func(t *testing.T) executionservice.FeatureDir { return in(filepath.Join(t.TempDir(), "missing")) },
		},
		{
			name: "a feature file's folder that cannot be had fails the scenario",
			dir: func(*testing.T) executionservice.FeatureDir {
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

func TestRemoveDir(t *testing.T) {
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
			shared.WithDir(dir)

			// Act
			_, err := removeDir(shared)(t.Context(), &godog.Scenario{}, nil)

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

func TestNewInitializerToolkit(t *testing.T) {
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
	status := runFeature(t.Context(), loaded(t, config.Configuration{}, coreSource{}), config.Configuration{}, driver, recordToolkits(&toolkits, cleansUp(nil)), in(t.TempDir()), ignoreActivity, twoScenarios)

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

func TestNewInitializerToolkitCleanup(t *testing.T) {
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
			status := runFeature(ctx, loaded(t, config.Configuration{}, coreSource{}), config.Configuration{}, driver, recordToolkits(&toolkits, tt.setup), in(t.TempDir()), ignoreActivity, tt.feature)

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

// activitySource declares sentences that write a scenario's State as the repository and the
// engines do; the last records a run and fails.
func activitySource(t *testing.T, types runtime.Types) Source {
	t.Helper()
	editRef := func(edit func(ref *step.GitRef, value string)) func(Scope) runtime.Invoker {
		return func(s Scope) runtime.Invoker {
			return runtime.Method(func(_ context.Context, value string) error {
				ref, _ := s.Shared.GitRef()
				edit(&ref, value)
				return s.Shared.WithGitRef(ref)
			})
		}
	}
	run := func(err error) func(Scope) runtime.Invoker {
		return func(s Scope) runtime.Invoker {
			return runtime.Method(func(_ context.Context, id string) error {
				if werr := s.Shared.WithWorkflow(step.Workflow{ID: id, URL: "https://ci.local/runs/" + id}); werr != nil {
					return werr
				}
				return err
			})
		}
	}
	nothing := func(Scope) runtime.Invoker {
		return runtime.Method(func(context.Context) error { return nil })
	}
	return sourceOf(t, slices.Concat(
		declared(t, types, "activity", nothing, "nothing changes"),
		declared(t, types, "activity", editRef(func(ref *step.GitRef, branch string) { ref.Branch = branch }), `the branch "{string}" is made`),
		declared(t, types, "activity", editRef(func(ref *step.GitRef, sha string) {
			ref.SHA, ref.Event, ref.At = sha, step.EventPush, pushedAt
		}), `the commit "{string}" is pushed`),
		declared(t, types, "activity", editRef(func(ref *step.GitRef, url string) {
			ref.MergeRequest, ref.Event, ref.At = step.MergeRequest{ID: 42, URL: url}, step.EventMergeRequest, openedAt
		}), `the merge request "{string}" is opened`),
		declared(t, types, "activity", run(nil), `the run "{string}" is found`),
		declared(t, types, "activity", run(errBoom), `the run "{string}" is started and the step fails`),
	), nil)
}

type activityReport struct {
	scenario string
	activity executionservice.EngineActivity
}

func recordActivity(reports *[]activityReport) executionservice.ActivityReporter {
	var mu sync.Mutex
	return func(p *godog.Scenario, activity executionservice.EngineActivity) {
		mu.Lock()
		defer mu.Unlock()
		*reports = append(*reports, activityReport{scenario: p.Name, activity: activity})
	}
}

func runs(ids ...string) []executionservice.WorkflowRun {
	out := make([]executionservice.WorkflowRun, 0, len(ids))
	for _, id := range ids {
		out = append(out, executionservice.WorkflowRun{ID: id, URL: "https://ci.local/runs/" + id})
	}
	return out
}

// TestNewInitializerReportsActivity runs features through godog on the root's initializer and
// pins the activity it reports after the steps that change the scenario's State.
func TestNewInitializerReportsActivity(t *testing.T) {
	tests := []struct {
		name        string
		feature     string
		dir         func(t *testing.T) executionservice.FeatureDir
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
				{scenario: "s", activity: executionservice.EngineActivity{Branch: "sauron/a"}},
				{scenario: "s", activity: executionservice.EngineActivity{Branch: "sauron/a", Commit: "9fceb02", GitEvent: "push", GitEventAt: pushedAt}},
			},
		},
		{
			name:    "a merge request: its id and URL",
			feature: "Feature: f\n  Scenario: s\n    Given the merge request \"" + mergeRequestURL + "\" is opened\n",
			wantReports: []activityReport{
				{scenario: "s", activity: executionservice.EngineActivity{MergeRequestID: 42, MergeRequestURL: mergeRequestURL, GitEvent: "merge_request", GitEventAt: openedAt}},
			},
		},
		{
			name: "runs A, B, then A found again: A, then A and B, and no third report",
			feature: "Feature: f\n  Scenario: s\n    Given the run \"A\" is found\n    And the run \"B\" is found\n" +
				"    And the run \"A\" is found\n",
			wantReports: []activityReport{
				{scenario: "s", activity: executionservice.EngineActivity{Workflows: runs("A")}},
				{scenario: "s", activity: executionservice.EngineActivity{Workflows: runs("A", "B")}},
			},
		},
		{
			name:       "a step that records a run and then fails still reports it",
			feature:    "Feature: f\n  Scenario: s\n    Given the run \"A\" is started and the step fails\n    Then nothing changes\n",
			wantStatus: 1,
			wantReports: []activityReport{
				{scenario: "s", activity: executionservice.EngineActivity{Workflows: runs("A")}},
			},
		},
		{
			name: "two scenarios: each report names its own and carries nothing of the other",
			feature: "Feature: f\n" +
				"  Scenario: one\n    Given the branch \"sauron/one\" is made\n    And the run \"A\" is found\n" +
				"  Scenario: two\n    Given the run \"B\" is found\n",
			wantReports: []activityReport{
				{scenario: "one", activity: executionservice.EngineActivity{Branch: "sauron/one"}},
				{scenario: "one", activity: executionservice.EngineActivity{Branch: "sauron/one", Workflows: runs("A")}},
				{scenario: "two", activity: executionservice.EngineActivity{Workflows: runs("B")}},
			},
		},
		{
			name:    "a scenario whose setup failed runs no step, so it reports nothing",
			feature: "Feature: f\n  Scenario: s\n    Given the branch \"sauron/a\" is made\n",
			dir: func(*testing.T) executionservice.FeatureDir {
				return func(string) (string, error) { return "", errBoom }
			},
			wantStatus: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{}
			catalog := loaded(t, cfg, coreSource{}, activitySource(t, typesOf(t, cfg)))
			driver := driverOf(&servicemock.MockBasedRepository{}, &servicemock.MockBasedEngine{}, idleCleaner())
			var toolkits []toolkitCall
			dir := in(t.TempDir())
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

// TestNewInitializerReportsActivityWhileAStepRuns pins that a run found by a step that then waits
// on it is reported before that step ends: the step passes only once the report came.
func TestNewInitializerReportsActivityWhileAStepRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		cfg := config.Configuration{}
		reported := make(chan struct{})
		var (
			once    sync.Once
			reports []activityReport
		)
		record := recordActivity(&reports)
		report := func(p *godog.Scenario, activity executionservice.EngineActivity) {
			record(p, activity)
			once.Do(func() { close(reported) })
		}
		awaits := func(s Scope) runtime.Invoker {
			return runtime.Method(func(_ context.Context, id string) error {
				if err := s.Shared.WithWorkflow(step.Workflow{ID: id, URL: "https://ci.local/runs/" + id}); err != nil {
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
		status := runFeature(t.Context(), catalog, cfg, driver, recordToolkits(&toolkits, cleansUp(nil)), in(t.TempDir()), report,
			"Feature: f\n  Scenario: s\n    Then the run \"A\" is found and awaited\n")

		// Assert
		assert.Equal(t, 0, status)
		assert.Equal(t, []activityReport{{scenario: "s", activity: executionservice.EngineActivity{Workflows: runs("A")}}}, reports)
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
		tk.On("Cleanup", mock.MatchedBy(detached)).Return(err).Once()
	}
}

// in gives dir as the folder of every feature file.
func in(dir string) executionservice.FeatureDir {
	return func(string) (string, error) { return dir, nil }
}

func runScenario(t *testing.T, dir executionservice.FeatureDir, driver builtin.Driver, feature string) int {
	t.Helper()
	var toolkits []toolkitCall
	cfg := config.Configuration{}
	return runFeature(t.Context(), loaded(t, cfg, coreSource{}), cfg, driver, recordToolkits(&toolkits, cleansUp(nil)), dir, ignoreActivity, feature)
}

// ignoreActivity is the reporter of a test that does not look at the activity.
func ignoreActivity(*godog.Scenario, executionservice.EngineActivity) {}

// featurePath is the uri runFeature gives its feature file.
const featurePath = "a.feature"

func runFeature(
	ctx context.Context, catalog *catalog, cfg config.Configuration, driver builtin.Driver, tools builtin.ToolkitFactory,
	dir executionservice.FeatureDir, report executionservice.ActivityReporter, contents string,
) int {
	drivers := func(service.CIState) builtin.Driver { return driver }
	suite := godog.TestSuite{
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			newInitializer(zap.NewNop(), catalog, drivers, tools, rc, cfg)(dir, report, sc)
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

// partsOf returns the values a test driver, a struct of interfaces, is made of.
func partsOf(driver builtin.Driver) []any {
	v := reflect.ValueOf(driver)
	parts := make([]any, v.NumField())
	for i := range parts {
		parts[i] = v.Field(i).Interface()
	}
	return parts
}
