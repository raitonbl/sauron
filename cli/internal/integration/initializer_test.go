package integration

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin"
	builtinmock "github.com/delfimarime/sauron/cli/internal/integration/builtin/mock"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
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

// rc is the run context of the bound feature, whose parameters it uses.
var rc = runtime.RunContext{Parameters: map[string]string{"project": "group/x", "branch": "main", "limit": "5m"}}

// filled matches the variables of the bound feature, its dynamic value filled.
func filled(vs []service.Variable) bool {
	return len(vs) == 1 && vs[0] == service.Variable{Name: "ref", Value: "main"}
}

// detached matches the ctx of a cleanup: the scenario's, cut from its cancellation.
func detached(ctx context.Context) bool {
	return ctx.Done() == nil
}

// failingFeature is a scenario whose step fails.
const failingFeature = `Feature: failing
  Scenario: push
    Given the project "group/x"
`

func TestNewInitializer(t *testing.T) {
	errBoom := errors.New("boom")
	enabled := config.Configuration{Execution: config.Execution{PostExecutionCleanup: config.Cleanup{Enabled: true}}}
	tests := []struct {
		name       string
		cfg        config.Configuration
		feature    string
		plugins    func(t *testing.T, types runtime.Types) []Source
		setup      func() (builtin.Driver, error)
		wantStatus int
	}{
		{
			name:    "a repository and an engine, cleaned up after the scenario",
			cfg:     enabled,
			feature: boundFeature,
			setup: func() (builtin.Driver, error) {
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
				return struct {
					service.Repository
					service.Engine
					Cleaner
					service.ArtifactSource
				}{repo, engine, c, &servicemock.MockBasedArtifactSource{}}, nil
			},
		},
		{
			name:    "the repository's CI, cleaned up without the merge requests when cleanup is off",
			feature: boundFeature,
			setup: func() (builtin.Driver, error) {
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
				return struct {
					service.Repository
					service.GitEngine
					Cleaner
					service.ArtifactSource
				}{repo, git, c, &servicemock.MockBasedArtifactSource{}}, nil
			},
		},
		{
			name:    "a failed scenario is cleaned up too",
			cfg:     enabled,
			feature: failingFeature,
			setup: func() (builtin.Driver, error) {
				repo := &servicemock.MockBasedRepository{}
				repo.On("Project", mock.Anything, "group/x").Return(nil, errBoom).Once()
				c := &MockBasedCleaner{}
				c.On("Cleanup", mock.MatchedBy(detached), lifecycle.UndoOptions{MergeRequests: true}).Return(nil).Once()
				return struct {
					service.Repository
					service.Engine
					Cleaner
					service.ArtifactSource
				}{repo, &servicemock.MockBasedEngine{}, c, &servicemock.MockBasedArtifactSource{}}, nil
			},
			wantStatus: 1,
		},
		{
			name:    "a cleanup that fails fails the scenario",
			cfg:     enabled,
			feature: boundFeature,
			setup: func() (builtin.Driver, error) {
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
				return struct {
					service.Repository
					service.Engine
					Cleaner
					service.ArtifactSource
				}{repo, engine, c, &servicemock.MockBasedArtifactSource{}}, nil
			},
			wantStatus: 1,
		},
		{
			name:    "no driver, so nothing to clean up",
			cfg:     enabled,
			feature: boundFeature,
			setup: func() (builtin.Driver, error) {
				return nil, errBoom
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
			setup: func() (builtin.Driver, error) {
				c := &MockBasedCleaner{}
				c.On("Cleanup", mock.MatchedBy(detached), lifecycle.UndoOptions{}).Return(nil).Once()
				return struct {
					service.Repository
					service.Engine
					Cleaner
					service.ArtifactSource
				}{&servicemock.MockBasedRepository{}, &servicemock.MockBasedEngine{}, c, &servicemock.MockBasedArtifactSource{}}, nil
			},
			wantStatus: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			driver, err := tt.setup()
			drivers := func(service.CIState) (builtin.Driver, error) { return driver, err }
			var toolkits []toolkitCall
			tools := recordToolkits(&toolkits, cleansUp(nil))
			sources := []Source{coreSource{}}
			if tt.plugins != nil {
				sources = append(sources, tt.plugins(t, typesOf(t, tt.cfg))...)
			}
			catalog := loaded(t, tt.cfg, sources...)
			featureDir := t.TempDir()
			suite := godog.TestSuite{
				ScenarioInitializer: func(sc *godog.ScenarioContext) {
					newInitializer(zap.NewNop(), catalog, drivers, tools, rc, tt.cfg)(Feature{Path: "bound.feature", Dir: featureDir}, sc)
				},
				Options: &godog.Options{
					DefaultContext:  t.Context(),
					Strict:          true,
					Format:          "progress",
					Output:          io.Discard,
					FeatureContents: []godog.Feature{{Name: "bound.feature", Contents: []byte(tt.feature)}},
					FS:              fstest.MapFS{},
				},
			}

			// Act
			status := suite.Run()

			// Assert
			assert.Equal(t, tt.wantStatus, status)
			if driver != nil {
				require.Len(t, toolkits, 1, "a toolkit per scenario")
				assert.Equal(t, driver, toolkits[0].source, "the driver is the toolkit's artifact source")
				toolkits[0].tk.AssertExpectations(t)
			} else {
				assert.Empty(t, toolkits)
			}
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
		driver := struct {
			service.Repository
			service.Engine
			Cleaner
			service.ArtifactSource
		}{repo, &servicemock.MockBasedEngine{}, c, &servicemock.MockBasedArtifactSource{}}

		// Act
		status := runScenario(t, Feature{Path: "a.feature", Dir: featureDir}, driver, failingFeature)

		// Assert
		assert.Equal(t, 0, status)
		require.Len(t, during, 1)
		assert.True(t, strings.HasPrefix(during[0].Name(), "scenario-"), during[0].Name())
		entries, err := os.ReadDir(featureDir)
		require.NoError(t, err)
		assert.Empty(t, entries)
	})

	t.Run("a folder that cannot be made fails the scenario", func(t *testing.T) {
		// Arrange
		c := &MockBasedCleaner{}
		c.On("Cleanup", mock.Anything, mock.Anything).Return(nil).Maybe()
		driver := struct {
			service.Repository
			service.Engine
			Cleaner
			service.ArtifactSource
		}{&servicemock.MockBasedRepository{}, &servicemock.MockBasedEngine{}, c, &servicemock.MockBasedArtifactSource{}}

		// Act
		status := runScenario(t, Feature{Path: "a.feature", Dir: filepath.Join(t.TempDir(), "missing")}, driver, failingFeature)

		// Assert
		assert.Equal(t, 1, status)
	})
}

func TestNewInitializerToolkit(t *testing.T) {
	const twoScenarios = failingFeature + `
  Scenario: again
    Given the project "group/x"
`
	tests := []struct {
		name    string
		feature string
		want    int
	}{
		{name: "a workspace and a toolkit per scenario, on its State and its driver", feature: twoScenarios, want: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			repo := &servicemock.MockBasedRepository{}
			repo.On("Project", mock.Anything, "group/x").Return(nil, nil)
			c := &MockBasedCleaner{}
			c.On("Cleanup", mock.Anything, mock.Anything).Return(nil)
			driver := struct {
				service.Repository
				service.Engine
				Cleaner
				service.ArtifactSource
			}{repo, &servicemock.MockBasedEngine{}, c, &servicemock.MockBasedArtifactSource{}}
			var toolkits []toolkitCall
			catalog := loaded(t, config.Configuration{}, coreSource{})
			suite := godog.TestSuite{
				ScenarioInitializer: func(sc *godog.ScenarioContext) {
					drivers := func(service.CIState) (builtin.Driver, error) { return driver, nil }
					newInitializer(zap.NewNop(), catalog, drivers, recordToolkits(&toolkits, cleansUp(nil)), rc, config.Configuration{})(Feature{Path: "a.feature", Dir: t.TempDir()}, sc)
				},
				Options: &godog.Options{
					DefaultContext:  t.Context(),
					Strict:          true,
					Format:          "progress",
					Output:          io.Discard,
					FeatureContents: []godog.Feature{{Name: "a.feature", Contents: []byte(tt.feature)}},
					FS:              fstest.MapFS{},
				},
			}

			// Act
			status := suite.Run()

			// Assert
			assert.Equal(t, 0, status)
			require.Len(t, toolkits, tt.want)
			assert.NotSame(t, toolkits[0].ws, toolkits[1].ws)
			for _, k := range toolkits {
				assert.Same(t, k.files, k.values, "the scenario's State holds its files and values")
				assert.Equal(t, driver, k.source)
				k.tk.AssertExpectations(t)
			}
			assert.NotSame(t, toolkits[0].files, toolkits[1].files)
		})
	}
}

func TestNewInitializerToolkitCleanup(t *testing.T) {
	errBoom := errors.New("boom")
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
			driver := struct {
				service.Repository
				service.Engine
				Cleaner
				service.ArtifactSource
			}{repo, &servicemock.MockBasedEngine{}, c, &servicemock.MockBasedArtifactSource{}}
			drivers := func(service.CIState) (builtin.Driver, error) { return driver, nil }
			var toolkits []toolkitCall
			catalog := loaded(t, config.Configuration{}, coreSource{})
			ctx := t.Context()
			if tt.timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.timeout)
				defer cancel()
			}
			suite := godog.TestSuite{
				ScenarioInitializer: func(sc *godog.ScenarioContext) {
					newInitializer(zap.NewNop(), catalog, drivers, recordToolkits(&toolkits, tt.setup), rc, config.Configuration{})(Feature{Path: "a.feature", Dir: t.TempDir()}, sc)
				},
				Options: &godog.Options{
					DefaultContext:  ctx,
					Strict:          true,
					Format:          "progress",
					Output:          io.Discard,
					FeatureContents: []godog.Feature{{Name: "a.feature", Contents: []byte(tt.feature)}},
					FS:              fstest.MapFS{},
				},
			}

			// Act
			status := suite.Run()

			// Assert
			assert.Equal(t, tt.wantStatus, status)
			require.Len(t, toolkits, 1)
			toolkits[0].tk.AssertExpectations(t)
			c.AssertExpectations(t)
		})
	}
}

// toolkitCall is what a ToolkitFactory was called with, and the toolkit it returned.
type toolkitCall struct {
	ws     *workspace.Workspace
	files  service.FileState
	values service.ValueState
	source service.ArtifactSource
	tk     *builtinmock.MockBasedToolkit
}

// recordToolkits is a ToolkitFactory that records each call in calls; setup sets the
// expectations of each toolkit it returns.
func recordToolkits(calls *[]toolkitCall, setup func(tk *builtinmock.MockBasedToolkit)) builtin.ToolkitFactory {
	return func(ws *workspace.Workspace, files service.FileState, values service.ValueState, source service.ArtifactSource) builtin.Toolkit {
		tk := &builtinmock.MockBasedToolkit{}
		setup(tk)
		*calls = append(*calls, toolkitCall{ws, files, values, source, tk})
		return tk
	}
}

// cleansUp expects the toolkit's cleanup once, after the scenario, returning err.
func cleansUp(err error) func(tk *builtinmock.MockBasedToolkit) {
	return func(tk *builtinmock.MockBasedToolkit) {
		tk.On("Cleanup", mock.MatchedBy(detached)).Return(err).Once()
	}
}

// runScenario runs feature, every scenario of f, on driver and returns godog's status.
func runScenario(t *testing.T, f Feature, driver builtin.Driver, feature string) int {
	t.Helper()
	drivers := func(service.CIState) (builtin.Driver, error) { return driver, nil }
	var toolkits []toolkitCall
	tools := recordToolkits(&toolkits, cleansUp(nil))
	cfg := config.Configuration{}
	catalog := loaded(t, cfg, coreSource{})
	suite := godog.TestSuite{
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			newInitializer(zap.NewNop(), catalog, drivers, tools, rc, cfg)(f, sc)
		},
		Options: &godog.Options{
			DefaultContext:  t.Context(),
			Strict:          true,
			Format:          "progress",
			Output:          io.Discard,
			FeatureContents: []godog.Feature{{Name: f.Path, Contents: []byte(feature)}},
			FS:              fstest.MapFS{},
		},
	}
	return suite.Run()
}

// partsOf returns the values a test driver, a struct of interfaces, is made of.
func partsOf(driver builtin.Driver) []any {
	if driver == nil {
		return nil
	}
	v := reflect.ValueOf(driver)
	parts := make([]any, v.NumField())
	for i := range parts {
		parts[i] = v.Field(i).Interface()
	}
	return parts
}
