package orchestrator

import (
	"errors"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/config"
	"github.com/delfimarime/hecate/cli/internal/engine/executor"
)

const (
	minimal = "Feature: x\n  Scenario: y\n    Given a\n"
	broken  = "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n"
)

// newFs returns an in-memory filesystem holding files, by path.
func newFs(t *testing.T, files map[string]string) afero.Fs {
	t.Helper()
	fs := afero.NewMemMapFs()
	for path, content := range files {
		require.NoError(t, afero.WriteFile(fs, path, []byte(content), 0o600))
	}
	return fs
}

// execution matches an execution of that many features, with or without logs.
func execution(features int, logs bool) any {
	return mock.MatchedBy(func(e executor.Execution) bool {
		return len(e.Features) == features && (e.Logs != nil) == logs && e.Concurrency == 4
	})
}

func TestRun(t *testing.T) {
	errExec := errors.New("godog crashed")
	files := map[string]string{
		"books/smoke/a.feature":        minimal,
		"books/smoke/team-a/b.feature": minimal,
		"single/deploy.feature":        minimal,
		"broken.feature":               broken,
	}
	passed := &executor.Report{Scenarios: []executor.ScenarioResult{{Outcome: executor.OutcomePassed}}}
	tests := []struct {
		name      string
		plan      Plan
		setup     func(exec *executor.MockBasedExecutor)
		wantUnits []string
		wantErr   error
	}{
		{
			name: "runs each unit as one execution, with logs under the log directory",
			plan: Plan{Paths: []string{"books/smoke", "single/deploy.feature"}, LogDir: "out"},
			setup: func(exec *executor.MockBasedExecutor) {
				exec.On("Execute", mock.Anything, execution(2, true)).Return(passed, nil).Once()
				exec.On("Execute", mock.Anything, execution(1, true)).Return(passed, nil).Once()
			},
			wantUnits: []string{"books/smoke", "single/deploy.feature"},
		},
		{
			name: "without a log directory, logs are discarded",
			plan: Plan{Paths: []string{"single/deploy.feature"}},
			setup: func(exec *executor.MockBasedExecutor) {
				exec.On("Execute", mock.Anything, execution(1, false)).Return(passed, nil).Once()
			},
			wantUnits: []string{"single/deploy.feature"},
		},
		{
			name:    "a missing path runs nothing",
			plan:    Plan{Paths: []string{"absent"}},
			wantErr: afero.ErrFileNotFound,
		},
		{
			name:    "a broken feature runs nothing",
			plan:    Plan{Paths: []string{"single/deploy.feature", "broken.feature"}},
			wantErr: errors.New("orchestrator: language: broken.feature"),
		},
		{
			name: "an executor error stops the run",
			plan: Plan{Paths: []string{"single/deploy.feature"}},
			setup: func(exec *executor.MockBasedExecutor) {
				exec.On("Execute", mock.Anything, mock.Anything).Return(nil, errExec).Once()
			},
			wantErr: errExec,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fs := newFs(t, files)
			exec := &executor.MockBasedExecutor{}
			if tt.setup != nil {
				tt.setup(exec)
			}
			cfg := config.Configuration{Execution: config.Execution{Concurrency: 4}}

			// Act
			got, err := New(fs, NewDiscovery(fs), exec, cfg).Run(t.Context(), tt.plan)

			// Assert
			exec.AssertExpectations(t)
			if tt.wantErr != nil {
				require.Error(t, err)
				if !errors.Is(err, tt.wantErr) {
					assert.ErrorContains(t, err, tt.wantErr.Error())
				}
				return
			}
			require.NoError(t, err)
			require.Len(t, got.Units, len(tt.wantUnits))
			for i, path := range tt.wantUnits {
				assert.Equal(t, path, got.Units[i].Unit.Path)
				assert.Equal(t, passed.Scenarios, got.Units[i].Scenarios)
			}
		})
	}
}

func TestResultPassed(t *testing.T) {
	ok := UnitResult{Scenarios: []executor.ScenarioResult{{Outcome: executor.OutcomePassed}}}
	failed := UnitResult{Scenarios: []executor.ScenarioResult{{Outcome: executor.OutcomePassed}, {Outcome: executor.OutcomeErrored}}}
	tests := []struct {
		name   string
		result *Result
		want   bool
	}{
		{name: "no unit", result: &Result{}, want: true},
		{name: "every unit passed", result: &Result{Units: []UnitResult{{}, ok}}, want: true},
		{name: "one failed scenario fails its unit and the result", result: &Result{Units: []UnitResult{ok, failed}}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.result.Passed()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var (
		orch      Orchestrator
		discovery Discovery
	)
	app := fx.New(
		fx.NopLogger,
		fx.Provide(afero.NewMemMapFs, func() executor.Executor { return &executor.MockBasedExecutor{} }),
		fx.Supply(config.Configuration{}),
		NewFxOptions(),
		fx.Populate(&orch, &discovery),
	)

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, orch)
	assert.NotNil(t, discovery)
}
