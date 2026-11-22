package integration

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"testing"
	"testing/fstest"
	"time"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/integration/builtin"
	pluginmock "github.com/delfimarime/hecate/cli/internal/integration/plugin/mock"
	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
	"github.com/delfimarime/hecate/cli/internal/integration/service"
	"github.com/delfimarime/hecate/cli/internal/integration/service/lifecycle"
	servicemock "github.com/delfimarime/hecate/cli/internal/integration/service/mock"
	"github.com/delfimarime/hecate/plugin-sdk/step"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

// recorder is a stepRegistry that keeps the step function of every sentence.
type recorder map[string]any

func (r recorder) Step(expr, stepFunc any) {
	r[expr.(string)] = stepFunc //nolint:forcetypeassert // the binders pass strings
}

// expectEvery lets m answer every method of api.
func expectEvery(m *mock.Mock, api reflect.Type) {
	for method := range api.Methods() {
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

// samples are a valid text of each placeholder the grammar uses but the textual ones,
// whose sample is v<n> for the n-th placeholder, so each argument can be told apart.
var samples = map[string]string{"int": "1", "status": "SUCCEEDED", "duration": "1m"}

// call calls stepFunc, bound to tc's sentence, with t's ctx, a sample of each
// placeholder and tc's table, and returns its error.
func call(t *testing.T, tc sentenceCase, stepFunc any) error {
	t.Helper()
	typ := reflect.TypeOf(stepFunc)
	in := []reflect.Value{reflect.ValueOf(t.Context())}
	for i, p := range expression.MustParse(string(tc.sentence)).Parameters {
		sample, ok := samples[p.Type]
		if p.Type == "string" || p.Type == "glob" || p.Type == "regexp" {
			sample, ok = fmt.Sprintf("v%d", i+1), true
		}
		require.True(t, ok, "no sample of {%s}", p.Name)
		in = append(in, reflect.ValueOf(sample))
	}
	if tc.table != nil {
		in = append(in, reflect.ValueOf(godogTable(tc.table)))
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
func contracts(git bool) (service.Repository, service.Engine, map[reflect.Type]*mock.Mock) {
	repository := &servicemock.MockBasedRepository{}
	expectEvery(&repository.Mock, typeOfRepository)
	mocks := map[reflect.Type]*mock.Mock{typeOfRepository: &repository.Mock}
	if !git {
		e := &servicemock.MockBasedEngine{}
		expectEvery(&e.Mock, typeOfEngine)
		mocks[typeOfEngine] = &e.Mock
		return repository, e, mocks
	}
	e := &servicemock.MockBasedGitEngine{}
	expectEvery(&e.Mock, typeOfGitEngine)
	mocks[typeOfEngine], mocks[typeOfGitEngine] = &e.Mock, &e.Mock
	return repository, e, mocks
}

// godogTable is rows as godog passes a step's table, the header first.
func godogTable(rows [][]string) *godog.Table {
	t := &godog.Table{}
	for _, r := range rows {
		cells := make([]*messages.PickleTableCell, len(r))
		for i, c := range r {
			cells[i] = &messages.PickleTableCell{Value: c}
		}
		t.Rows = append(t.Rows, &messages.PickleTableRow{Cells: cells})
	}
	return t
}

// assertCalls asserts that calling stepFunc calls tc's method on want with tc's args
// after ctx, and nothing else.
func assertCalls(t *testing.T, tc sentenceCase, stepFunc any, want *mock.Mock, mocks map[reflect.Type]*mock.Mock) {
	t.Helper()
	method := tc.method
	for _, m := range mocks {
		m.Calls = nil
	}
	assert.NoError(t, call(t, tc, stepFunc), method)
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
		assert.Equal(t, tc.args, []any(want.Calls[0].Arguments[1:]), method)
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
			b := binder{runtime.NewBinder(nil, decoders()...)}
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
					assert.ErrorIs(t, call(t, tc, stepFunc), ErrNotGitEngine, "%s.%s", tc.api.Name(), tc.method)
					continue
				}
				assertCalls(t, tc, stepFunc, m, mocks)
			}
			assert.Len(t, steps, want, "no sentence beyond the grammar")
		})
	}
}

func TestBindRejectsBeforeTheMethod(t *testing.T) {
	tests := []struct {
		name     string
		sentence Sentence
		args     []any
		wantErr  error
		wantMsg  string
	}{
		{"an unknown workflow status", SentenceWorkflowStatusShouldBe, []any{"DONE"}, service.ErrUnknownStatus, `{status}: step: "DONE" is not a service.Status: service: unknown status`},
		{"an unknown job status", SentenceJobStatusShouldBe, []any{"build", "DONE"}, service.ErrUnknownStatus, ""},
		{"variables without a name column", SentenceWorkflowIsStartedOnBranchWithVariables, []any{godogTable([][]string{{"key", "value"}})}, step.ErrTable, ""},
		{"artifacts without an artifact column", SentenceWorkflowShouldHaveTheArtifacts, []any{godogTable([][]string{{"name"}, {"report"}})}, step.ErrTable, ""},
		{"a jobs row with an unknown status", SentenceJobsShouldBe, []any{godogTable([][]string{{"name", "status"}, {"build", "DONE"}})}, service.ErrUnknownStatus, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			_, engine, mocks := contracts(false)
			steps := recorder{}
			bindToEngine(steps, binder{runtime.NewBinder(nil, decoders()...)}, engine)
			in := []reflect.Value{reflect.ValueOf(t.Context())}
			for _, a := range tt.args {
				in = append(in, reflect.ValueOf(a))
			}

			// Act
			out := reflect.ValueOf(steps[tt.sentence.Regexp()]).Call(in)

			// Assert
			err, _ := out[len(out)-1].Interface().(error)
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
			}
			assert.Empty(t, mocks[typeOfEngine].Calls)
		})
	}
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
		setup      func(reg *pluginmock.MockBasedRegistry) (builtin.Driver, error)
		wantStatus int
	}{
		{
			name:    "a repository and an engine, cleaned up after the scenario",
			cfg:     enabled,
			feature: boundFeature,
			setup: func(reg *pluginmock.MockBasedRegistry) (builtin.Driver, error) {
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
				reg.On("BindTo", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				return struct {
					service.Repository
					service.Engine
					Cleaner
				}{repo, engine, c}, nil
			},
		},
		{
			name:    "the repository's CI, cleaned up without the merge requests when cleanup is off",
			feature: boundFeature,
			setup: func(reg *pluginmock.MockBasedRegistry) (builtin.Driver, error) {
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
				reg.On("BindTo", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				return struct {
					service.Repository
					service.GitEngine
					Cleaner
				}{repo, git, c}, nil
			},
		},
		{
			name:    "a failed scenario is cleaned up too",
			cfg:     enabled,
			feature: failingFeature,
			setup: func(reg *pluginmock.MockBasedRegistry) (builtin.Driver, error) {
				repo := &servicemock.MockBasedRepository{}
				repo.On("Project", mock.Anything, "group/x").Return(nil, errBoom).Once()
				c := &MockBasedCleaner{}
				c.On("Cleanup", mock.MatchedBy(detached), lifecycle.UndoOptions{MergeRequests: true}).Return(nil).Once()
				reg.On("BindTo", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				return struct {
					service.Repository
					service.Engine
					Cleaner
				}{repo, &servicemock.MockBasedEngine{}, c}, nil
			},
			wantStatus: 1,
		},
		{
			name:    "a cleanup that fails fails the scenario",
			cfg:     enabled,
			feature: boundFeature,
			setup: func(reg *pluginmock.MockBasedRegistry) (builtin.Driver, error) {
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
				reg.On("BindTo", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				return struct {
					service.Repository
					service.Engine
					Cleaner
				}{repo, engine, c}, nil
			},
			wantStatus: 1,
		},
		{
			name:    "no driver, so nothing to clean up",
			cfg:     enabled,
			feature: boundFeature,
			setup: func(reg *pluginmock.MockBasedRegistry) (builtin.Driver, error) {
				reg.On("BindTo", mock.Anything, mock.Anything, mock.Anything).Return(nil)
				return nil, errBoom
			},
			wantStatus: 1,
		},
		{
			name:    "plugins that cannot bind",
			feature: boundFeature,
			setup: func(reg *pluginmock.MockBasedRegistry) (builtin.Driver, error) {
				c := &MockBasedCleaner{}
				c.On("Cleanup", mock.MatchedBy(detached), lifecycle.UndoOptions{}).Return(nil).Once()
				reg.On("BindTo", mock.Anything, mock.Anything, mock.Anything).Return(errBoom)
				return struct {
					service.Repository
					service.Engine
					Cleaner
				}{&servicemock.MockBasedRepository{}, &servicemock.MockBasedEngine{}, c}, nil
			},
			wantStatus: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			registry := &pluginmock.MockBasedRegistry{}
			driver, err := tt.setup(registry)
			drivers := func(service.CIState) (builtin.Driver, error) { return driver, err }
			suite := godog.TestSuite{
				ScenarioInitializer: newInitializer(zap.NewNop(), registry, drivers, rc, tt.cfg),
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
