package integration

import (
	"errors"
	"io"
	"reflect"
	"testing"
	"testing/fstest"
	"time"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/integration/builtin"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
	"github.com/delfimarime/hecate/cli/internal/integration/state"
	"github.com/delfimarime/hecate/cli/pkg/kit/notation"
	sharedstate "github.com/delfimarime/hecate/cli/pkg/plugin"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
)

// recorder is a stepRegistry that keeps the step function of every sentence.
type recorder map[string]any

func (r recorder) Step(expr, stepFunc any) {
	r[expr.(string)] = stepFunc //nolint:forcetypeassert // the binders pass strings
}

// expectEvery lets m answer every method of api but Not and NotGit.
func expectEvery(m *mock.Mock, api reflect.Type) {
	for method := range api.Methods() {
		if method.Name == "Not" || method.Name == "NotGit" {
			continue
		}
		args := make([]any, method.Type.NumIn())
		for i := range args {
			args[i] = mock.Anything
		}
		call := m.On(method.Name, args...)
		if method.Type.NumOut() == 2 {
			call.Return(nil, nil)
		} else {
			call.Return(nil)
		}
	}
}

// samples are a valid text of each placeholder the grammar uses.
var samples = map[string]string{"string": "x", "glob": "x", "regexp": "x", "int": "1", "status": "SUCCEEDED", "duration": "1m"}

// call calls stepFunc, bound to sentence, with t's ctx, a sample of each placeholder and
// no block, and returns its error.
func call(t *testing.T, sentence Sentence, stepFunc any) error {
	t.Helper()
	typ := reflect.TypeOf(stepFunc)
	in := []reflect.Value{reflect.ValueOf(t.Context())}
	for _, p := range notation.MustParse(string(sentence)).Types {
		sample, ok := samples[p.Name]
		require.True(t, ok, "no sample of {%s}", p.Name)
		in = append(in, reflect.ValueOf(sample))
	}
	for i := len(in); i < typ.NumIn(); i++ {
		in = append(in, reflect.Zero(typ.In(i)))
	}
	out := reflect.ValueOf(stepFunc).Call(in)
	err, _ := out[len(out)-1].Interface().(error)
	return err
}

// contracts returns a repository and an engine (a GitEngine when git) that answer
// every method, and the mock that answers each contract's methods.
func contracts(git bool) (workflow.Repository, workflow.Engine, map[reflect.Type]*mock.Mock) {
	repository, negated, negatedGit := &workflow.MockBasedRepository{}, &workflow.MockBasedNegatedEngine{}, &workflow.MockBasedNegatedGitEngine{}
	expectEvery(&repository.Mock, typeOfRepository)
	expectEvery(&negated.Mock, typeOfNegatedEngine)
	expectEvery(&negatedGit.Mock, typeOfNegatedGitEngine)
	mocks := map[reflect.Type]*mock.Mock{typeOfRepository: &repository.Mock, typeOfNegatedEngine: &negated.Mock}
	if !git {
		e := &workflow.MockBasedEngine{}
		expectEvery(&e.Mock, typeOfEngine)
		e.On("Not").Return(negated)
		mocks[typeOfEngine] = &e.Mock
		return repository, e, mocks
	}
	e := &workflow.MockBasedGitEngine{}
	expectEvery(&e.Mock, typeOfGitEngine)
	e.On("Not").Return(negated)
	e.On("NotGit").Return(negatedGit)
	mocks[typeOfEngine], mocks[typeOfGitEngine], mocks[typeOfNegatedGitEngine] = &e.Mock, &e.Mock, &negatedGit.Mock
	return repository, e, mocks
}

// assertCalls asserts that calling stepFunc calls method on want and nothing else.
func assertCalls(t *testing.T, sentence Sentence, stepFunc any, want *mock.Mock, mocks map[reflect.Type]*mock.Mock, method string) {
	t.Helper()
	for _, m := range mocks {
		m.Calls = nil
	}
	assert.NoError(t, call(t, sentence, stepFunc), method)
	calls := 0
	seen := map[*mock.Mock]bool{}
	for _, m := range mocks {
		if !seen[m] { // the GitEngine mock answers two contracts
			seen[m] = true
			calls += len(m.Calls)
		}
	}
	assert.Equal(t, 1, calls, method)
	if assert.Len(t, want.Calls, 1, method) {
		assert.Equal(t, method, want.Calls[0].Method)
	}
}

func TestBind(t *testing.T) {
	tests := []struct {
		name string
		git  bool
	}{
		{name: "a plain engine"},
		{name: "the repository's CI", git: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			repository, engine, mocks := contracts(tt.git)
			steps := recorder{}

			// Act
			b := binder{notation.NewBinder(nil)}
			bindToRepository(steps, b, repository)
			bindToEngine(steps, b, engine)

			// Assert
			want := 0
			for _, tc := range sentenceCases {
				m, ok := mocks[tc.api]
				stepFunc, bound := steps[tc.sentence.Regexp()]
				want++
				if !assert.True(t, bound, "%s.%s is not bound", tc.api.Name(), tc.method) {
					continue
				}
				if !ok { // a Git-only sentence on a plain engine
					assert.ErrorIs(t, call(t, tc.sentence, stepFunc), ErrNotGitEngine, "%s.%s", tc.api.Name(), tc.method)
					continue
				}
				assertCalls(t, tc.sentence, stepFunc, m, mocks, tc.method)
			}
			assert.Len(t, steps, want, "no sentence beyond the grammar")
		})
	}
}

// plainEngine is an Engine mock that is not a GitEngine.
func plainEngine() *workflow.MockBasedEngine {
	e := &workflow.MockBasedEngine{}
	e.On("Not").Return(&workflow.MockBasedNegatedEngine{})
	return e
}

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
var rc = state.RunContext{Parameters: map[string]string{"project": "group/x", "branch": "main", "limit": "5m"}}

// filled matches the variables table of the bound feature, its dynamic value filled.
func filled(p *godog.Table) bool {
	return len(p.Rows) == 2 && p.Rows[1].Cells[1].Value == "main"
}

func TestNewInitializer(t *testing.T) {
	errBoom := errors.New("boom")
	tests := []struct {
		name       string
		setup      func(reg *plugin.MockBasedRegistry) (builtin.Driver, error)
		wantStatus int
	}{
		{
			name: "a repository and an engine",
			setup: func(reg *plugin.MockBasedRegistry) (builtin.Driver, error) {
				repo := &workflow.MockBasedRepository{}
				repo.On("Project", mock.Anything, "group/x").Return(nil, nil).Once()
				repo.On("CommitIsPushed", mock.Anything).Return(nil, nil).Once()
				engine := plainEngine()
				engine.On("WorkflowIsStartedOnBranchWithVariables", mock.Anything, mock.MatchedBy(filled)).Return(nil, nil).Once()
				engine.On("WorkflowIsStartedOnCommit", mock.Anything).Return(nil, nil).Once()
				engine.On("JobShouldExist", mock.Anything, "build").Return(nil).Once()
				engine.On("JobShouldTakeAtMost", mock.Anything, "build", 5*time.Minute).Return(nil).Once()
				reg.On("BindTo", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				return struct {
					workflow.Repository
					workflow.Engine
				}{repo, engine}, nil
			},
		},
		{
			name: "the repository's CI",
			setup: func(reg *plugin.MockBasedRegistry) (builtin.Driver, error) {
				repo := &workflow.MockBasedRepository{}
				repo.On("Project", mock.Anything, "group/x").Return(nil, nil).Once()
				repo.On("CommitIsPushed", mock.Anything).Return(nil, nil).Once()
				git := &workflow.MockBasedGitEngine{}
				git.On("Not").Return(&workflow.MockBasedNegatedEngine{})
				git.On("NotGit").Return(&workflow.MockBasedNegatedGitEngine{})
				git.On("WorkflowIsStartedOnBranchWithVariables", mock.Anything, mock.MatchedBy(filled)).Return(nil, nil).Once()
				git.On("WorkflowIsStartedOnCommit", mock.Anything).Return(nil, nil).Once()
				git.On("JobShouldExist", mock.Anything, "build").Return(nil).Once()
				git.On("JobShouldTakeAtMost", mock.Anything, "build", 5*time.Minute).Return(nil).Once()
				reg.On("BindTo", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				return struct {
					workflow.Repository
					workflow.GitEngine
				}{repo, git}, nil
			},
		},
		{
			name: "no driver",
			setup: func(reg *plugin.MockBasedRegistry) (builtin.Driver, error) {
				reg.On("BindTo", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				return nil, errBoom
			},
			wantStatus: 1,
		},
		{
			name: "plugins that cannot bind",
			setup: func(reg *plugin.MockBasedRegistry) (builtin.Driver, error) {
				reg.On("BindTo", mock.Anything, mock.Anything, mock.Anything).Return(errBoom)
				return struct {
					workflow.Repository
					workflow.Engine
				}{&workflow.MockBasedRepository{}, plainEngine()}, nil
			},
			wantStatus: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			registry := &plugin.MockBasedRegistry{}
			driver, err := tt.setup(registry)
			drivers := func(sharedstate.CIState) (builtin.Driver, error) { return driver, err }
			suite := godog.TestSuite{
				ScenarioInitializer: newInitializer(zap.NewNop(), registry, drivers, rc),
				Options: &godog.Options{
					DefaultContext:  t.Context(),
					Strict:          true,
					Format:          "progress",
					Output:          io.Discard,
					FeatureContents: []godog.Feature{{Name: "bound.feature", Contents: []byte(boundFeature)}},
					FS:              fstest.MapFS{},
				},
			}

			// Act
			status := suite.Run()

			// Assert
			assert.Equal(t, tt.wantStatus, status)
			mock.AssertExpectationsForObjects(t, append(partsOf(driver), registry)...)
		})
	}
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
