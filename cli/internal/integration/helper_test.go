package integration

import (
	"errors"
	"io"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
)

// recorder is a stepper that keeps the step function of every sentence.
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

// call calls stepFunc with t's ctx and the zero value of every other argument.
func call(t *testing.T, stepFunc any) {
	t.Helper()
	typ := reflect.TypeOf(stepFunc)
	in := []reflect.Value{reflect.ValueOf(t.Context())}
	for i := 1; i < typ.NumIn(); i++ {
		in = append(in, reflect.Zero(typ.In(i)))
	}
	reflect.ValueOf(stepFunc).Call(in)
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
func assertCalls(t *testing.T, stepFunc any, want *mock.Mock, mocks map[reflect.Type]*mock.Mock, method string) {
	t.Helper()
	for _, m := range mocks {
		m.Calls = nil
	}
	call(t, stepFunc)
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
			bindToRepository(steps, repository)
			bindToEngine(steps, engine)

			// Assert
			want := 0
			for _, tc := range sentenceCases {
				m, ok := mocks[tc.api]
				stepFunc, bound := steps[string(tc.sentence)]
				if !ok {
					assert.False(t, bound, "%s.%s is bound", tc.api.Name(), tc.method)
					continue
				}
				want++
				if assert.True(t, bound, "%s.%s is not bound", tc.api.Name(), tc.method) {
					assertCalls(t, stepFunc, m, mocks, tc.method)
				}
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
    Given the project "group/x"
    When a commit is pushed with parameters:
      | name | value |
      | ref  | main  |
    And the workflow is started on the branch
    Then job "build" should exist
`

func TestNewInitializer(t *testing.T) {
	errBoom := errors.New("boom")
	tests := []struct {
		name       string
		setup      func(r *workflow.MockBasedRepositoryFactory, e *workflow.MockBasedEngineFactory, reg *plugin.MockBasedRegistry)
		wantStatus int
	}{
		{
			name: "every step bound",
			setup: func(r *workflow.MockBasedRepositoryFactory, e *workflow.MockBasedEngineFactory, reg *plugin.MockBasedRegistry) {
				repo := &workflow.MockBasedRepository{}
				repo.On("Project", mock.Anything, "group/x").Return(nil, nil).Once()
				repo.On("CommitIsPushed", mock.Anything, mock.MatchedBy(func(p *godog.Table) bool { return len(p.Rows) == 2 })).Return(nil, nil).Once()
				engine := plainEngine()
				engine.On("WorkflowIsStartedOnBranch", mock.Anything, (*godog.Table)(nil)).Return(nil, nil).Once()
				engine.On("JobShouldExist", mock.Anything, "build").Return(nil).Once()
				r.On("New", mock.Anything).Return(repo, nil)
				e.On("New", mock.Anything).Return(engine, nil)
				reg.On("BindTo", mock.Anything).Return(nil)
			},
		},
		{
			name: "no repository",
			setup: func(r *workflow.MockBasedRepositoryFactory, e *workflow.MockBasedEngineFactory, reg *plugin.MockBasedRegistry) {
				r.On("New", mock.Anything).Return(nil, errBoom)
				e.On("New", mock.Anything).Return(plainEngine(), nil)
				reg.On("BindTo", mock.Anything).Return(nil)
			},
			wantStatus: 1,
		},
		{
			name: "plugins that cannot bind",
			setup: func(r *workflow.MockBasedRepositoryFactory, e *workflow.MockBasedEngineFactory, reg *plugin.MockBasedRegistry) {
				r.On("New", mock.Anything).Return(&workflow.MockBasedRepository{}, nil)
				e.On("New", mock.Anything).Return(plainEngine(), nil)
				reg.On("BindTo", mock.Anything).Return(errBoom)
			},
			wantStatus: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			repositories, engines, registry := &workflow.MockBasedRepositoryFactory{}, &workflow.MockBasedEngineFactory{}, &plugin.MockBasedRegistry{}
			tt.setup(repositories, engines, registry)
			suite := godog.TestSuite{
				ScenarioInitializer: newInitializer(zap.NewNop(), registry, engines, repositories),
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
			mock.AssertExpectationsForObjects(t, repositories, engines, registry)
		})
	}
}
