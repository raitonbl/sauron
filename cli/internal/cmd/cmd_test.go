package cmd

import (
	"bytes"
	"errors"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/cli/internal/config"
	"github.com/delfimarime/hecate/cli/internal/engine/executor"
	"github.com/delfimarime/hecate/cli/internal/engine/language"
	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	"github.com/delfimarime/hecate/cli/internal/usecase"
	runcase "github.com/delfimarime/hecate/cli/internal/usecase/run"
	validatecase "github.com/delfimarime/hecate/cli/internal/usecase/validate"
)

var (
	book     = orchestrator.Unit{Book: "smoke", Path: "books/smoke"}
	feature  = orchestrator.Unit{Path: "single.feature"}
	errBoom  = errors.New("boom")
	errWrite = errors.New("broken pipe")
)

// newWriter returns an output that keeps what is written to it and answers err.
func newWriter(t *testing.T, err error) (*MockBasedWriter, *bytes.Buffer) {
	t.Helper()
	var written bytes.Buffer
	w := &MockBasedWriter{}
	w.On("Write", mock.Anything).Run(func(args mock.Arguments) { written.Write(args.Get(0).([]byte)) }).Return(0, err)
	return w, &written
}

// assertErr checks err against want, which is nil when no error is expected.
func assertErr(t *testing.T, want, err error) {
	t.Helper()
	if want == nil {
		assert.NoError(t, err)
		return
	}
	assert.ErrorContains(t, err, want.Error())
}

func TestVersion(t *testing.T) {
	tests := []struct {
		name     string
		writeErr error
		want     string
		wantErr  error
	}{
		{name: "prints the name, the version and the hash", want: "hecate 0.0.1-SNAPSHOT (abc)\n"},
		{name: "reports an output that cannot be written", writeErr: errWrite, wantErr: errWrite},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			out, written := newWriter(t, tt.writeErr)

			// Act
			err := version(out, config.BuildInfo{Name: "hecate", Version: "0.0.1-SNAPSHOT", Hash: "abc"})

			// Assert
			assertErr(t, tt.wantErr, err)
			if tt.want != "" {
				assert.Equal(t, tt.want, written.String())
			}
		})
	}
}

func TestRunWith(t *testing.T) {
	scenario := func(name string) language.Scenario {
		return language.Scenario{
			Source: language.Source{Path: "books/smoke/a.feature"},
			Pickle: &messages.Pickle{Name: name, Location: &messages.Location{Line: 3}},
		}
	}
	passed := &runcase.Result{Units: []orchestrator.UnitResult{{Unit: book, Scenarios: []executor.ScenarioResult{
		{Scenario: scenario("deploys"), Outcome: executor.OutcomePassed},
	}}}}
	tests := []struct {
		name     string
		result   *runcase.Result
		err      error
		writeErr error
		want     []string
		wantErr  error
	}{
		{
			name:   "every unit passed",
			result: passed,
			want:   []string{"book smoke (books/smoke): passed\n", "  passed   books/smoke/a.feature:3 deploys\n"},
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
		{name: "use case error", err: errBoom, wantErr: errBoom},
		{name: "an output that cannot be written", result: passed, writeErr: errWrite, wantErr: errors.New("print result: broken pipe")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := runcase.Request{Paths: []string{"books/smoke"}}
			uc := &usecase.MockBasedUseCase[runcase.Request, *runcase.Result]{}
			uc.On("Execute", mock.Anything, req).Return(tt.result, tt.err).Once()
			out, written := newWriter(t, tt.writeErr)

			// Act
			err := runWith(t.Context(), out, uc, req)

			// Assert
			uc.AssertExpectations(t)
			assertErr(t, tt.wantErr, err)
			for _, w := range tt.want {
				assert.Contains(t, written.String(), w)
			}
		})
	}
}

func TestValidateWith(t *testing.T) {
	src := language.Source{Path: "books/smoke/a.feature"}
	valid := &validatecase.Result{Units: []validatecase.UnitReport{{Unit: book, Features: []validatecase.FeatureReport{
		{Source: src, Scenarios: 2},
	}}}}
	tests := []struct {
		name     string
		result   *validatecase.Result
		err      error
		writeErr error
		want     []string
		wantErr  error
	}{
		{
			name:   "every unit valid",
			result: valid,
			want:   []string{"book smoke (books/smoke): valid\n", "  ok       books/smoke/a.feature (2 scenarios)\n"},
		},
		{
			name: "an invalid feature makes its unit and the command invalid",
			result: &validatecase.Result{Units: []validatecase.UnitReport{{Unit: feature, Features: []validatecase.FeatureReport{
				{Source: src, Err: errors.New("parser errors")},
			}}}},
			want:    []string{"feature single.feature: invalid\n", "  invalid  books/smoke/a.feature: parser errors\n"},
			wantErr: errInvalidFeatures,
		},
		{name: "use case error", err: errBoom, wantErr: errBoom},
		{name: "an output that cannot be written", result: valid, writeErr: errWrite, wantErr: errors.New("print report: broken pipe")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := validatecase.Request{Paths: []string{"books/smoke"}}
			uc := &usecase.MockBasedUseCase[validatecase.Request, *validatecase.Result]{}
			uc.On("Execute", mock.Anything, req).Return(tt.result, tt.err).Once()
			out, written := newWriter(t, tt.writeErr)

			// Act
			err := validateWith(t.Context(), out, uc, req)

			// Assert
			uc.AssertExpectations(t)
			assertErr(t, tt.wantErr, err)
			for _, w := range tt.want {
				assert.Contains(t, written.String(), w)
			}
		})
	}
}
