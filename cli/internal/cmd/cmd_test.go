package cmd

import (
	"bytes"
	"errors"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap/zapcore"

	"github.com/delfimarime/hecate/cli/internal/config"
	"github.com/delfimarime/hecate/cli/internal/engine/executor"
	"github.com/delfimarime/hecate/cli/internal/engine/language"
	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	runcase "github.com/delfimarime/hecate/cli/internal/usecase/run"
	"github.com/delfimarime/hecate/cli/internal/usecase/usecasetest"
	validatecase "github.com/delfimarime/hecate/cli/internal/usecase/validate"
)

var (
	book    = orchestrator.Unit{Book: "smoke", Path: "books/smoke"}
	feature = orchestrator.Unit{Path: "single.feature"}
)

func TestVersion(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, version(&out, config.BuildInfo{Name: "hecate", Version: "0.0.1-SNAPSHOT", Hash: "abc"}))
	assert.Equal(t, "hecate 0.0.1-SNAPSHOT (abc)\n", out.String())
}

func TestRunWith(t *testing.T) {
	scenario := func(name string) language.Scenario {
		return language.Scenario{
			Source: language.Source{Path: "books/smoke/a.feature"},
			Pickle: &messages.Pickle{Name: name, Location: &messages.Location{Line: 3}},
		}
	}
	tests := []struct {
		name    string
		result  *runcase.Result
		err     error
		want    []string
		wantErr error
	}{
		{
			name: "every unit passed",
			result: &runcase.Result{Units: []orchestrator.UnitResult{{Unit: book, Scenarios: []executor.ScenarioResult{
				{Scenario: scenario("deploys"), Outcome: executor.OutcomePassed},
			}}}},
			want: []string{"book smoke (books/smoke): passed\n", "  passed   books/smoke/a.feature:3 deploys\n"},
		},
		{
			name: "a failed scenario fails its unit and the command",
			result: &runcase.Result{Units: []orchestrator.UnitResult{
				{Unit: book, Scenarios: []executor.ScenarioResult{
					{Scenario: scenario("deploys"), Outcome: executor.OutcomePassed},
					{Scenario: scenario("waits"), Outcome: executor.OutcomeErrored, Err: executor.ErrNotImplemented},
				}},
				{Unit: feature, Scenarios: []executor.ScenarioResult{{Scenario: scenario("x"), Outcome: executor.OutcomePassed}}},
			}},
			want:    []string{"book smoke (books/smoke): failed\n", "waits: executor: step not implemented\n", "feature single.feature: passed\n"},
			wantErr: errScenariosFailed,
		},
		{
			name:    "use case error",
			err:     errors.New("boom"),
			wantErr: errors.New("boom"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := runcase.Request{Paths: []string{"books/smoke"}}
			uc := &usecasetest.MockBasedUseCase[runcase.Request, *runcase.Result]{}
			uc.On("Execute", mock.Anything, req).Return(tt.result, tt.err)
			var out bytes.Buffer

			err := runWith(t.Context(), &out, uc, req)

			uc.AssertExpectations(t)
			assertErr(t, tt.wantErr, err)
			for _, w := range tt.want {
				assert.Contains(t, out.String(), w)
			}
		})
	}
}

func TestValidateWith(t *testing.T) {
	src := language.Source{Path: "books/smoke/a.feature"}
	tests := []struct {
		name    string
		result  *validatecase.Result
		err     error
		want    []string
		wantErr error
	}{
		{
			name: "every unit valid",
			result: &validatecase.Result{Units: []validatecase.UnitReport{{Unit: book, Features: []validatecase.FeatureReport{
				{Source: src, Scenarios: 2},
			}}}},
			want: []string{"book smoke (books/smoke): valid\n", "  ok       books/smoke/a.feature (2 scenarios)\n"},
		},
		{
			name: "an invalid feature makes its unit and the command invalid",
			result: &validatecase.Result{Units: []validatecase.UnitReport{{Unit: feature, Features: []validatecase.FeatureReport{
				{Source: src, Err: errors.New("parser errors")},
			}}}},
			want:    []string{"feature single.feature: invalid\n", "  invalid  books/smoke/a.feature: parser errors\n"},
			wantErr: errInvalidFeatures,
		},
		{
			name:    "use case error",
			err:     errors.New("boom"),
			wantErr: errors.New("boom"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validatecase.Request{Paths: []string{"books/smoke"}}
			uc := &usecasetest.MockBasedUseCase[validatecase.Request, *validatecase.Result]{}
			uc.On("Execute", mock.Anything, req).Return(tt.result, tt.err)
			var out bytes.Buffer

			err := validateWith(t.Context(), &out, uc, req)

			uc.AssertExpectations(t)
			assertErr(t, tt.wantErr, err)
			for _, w := range tt.want {
				assert.Contains(t, out.String(), w)
			}
		})
	}
}

// TestCommandsThroughTheGraph runs both handlers end to end through the real graph,
// with the operating system's filesystem swapped for an in-memory one.
func TestCommandsThroughTheGraph(t *testing.T) {
	build := config.BuildInfo{Name: "hecate"}
	fs := afero.NewMemMapFs()
	require.NoError(t, afero.WriteFile(fs, "books/smoke/deploy.feature", []byte("Feature: x\n  Scenario: Deploy waits\n    Given a\n"), 0o600))
	var logs bytes.Buffer
	graph := func(opts ...config.Option) fx.Option {
		return fx.Options(
			newFxOptions(build, opts...),
			fx.Decorate(func(afero.Fs) afero.Fs { return fs }),
			fx.Decorate(func(zapcore.WriteSyncer) zapcore.WriteSyncer { return zapcore.AddSync(&logs) }),
		)
	}

	t.Run("validate", func(t *testing.T) {
		var out bytes.Buffer
		require.NoError(t, validate(t.Context(), &out, graph(), validatecase.Request{Paths: []string{"books/smoke"}}))
		assert.Contains(t, out.String(), "book smoke (books/smoke): valid")
	})

	t.Run("run writes logs and fails with the skeleton engine", func(t *testing.T) {
		var out bytes.Buffer
		err := run(t.Context(), &out, graph(), runcase.Request{Paths: []string{"books/smoke"}, LogDir: "logs"})
		require.ErrorIs(t, err, errScenariosFailed)
		assert.Contains(t, out.String(), executor.ErrNotImplemented.Error())
		exists, err := afero.Exists(fs, "logs/smoke/deploy/Deploy-waits.log")
		require.NoError(t, err)
		assert.True(t, exists)
	})

	t.Run("a bad override is reported by its own error", func(t *testing.T) {
		err := run(t.Context(), &bytes.Buffer{}, graph(config.WithOverrides("no-equals")), runcase.Request{Paths: []string{"books/smoke"}})
		require.Error(t, err)
		assert.Equal(t, `config: override "no-equals" is not key=value`, err.Error())
	})

	t.Run("a missing configuration file is reported by its own error", func(t *testing.T) {
		err := validate(t.Context(), &bytes.Buffer{}, graph(config.WithFile("/absent.yaml")), validatecase.Request{Paths: []string{"books/smoke"}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "config: read /absent.yaml")
	})
}

func assertErr(t *testing.T, want, got error) {
	t.Helper()
	if want == nil {
		require.NoError(t, got)
		return
	}
	require.Error(t, got)
	assert.Equal(t, want.Error(), got.Error())
}
