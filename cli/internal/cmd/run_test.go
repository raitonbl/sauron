package cmd

import (
	"errors"
	"path/filepath"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/engine/executor"
	"github.com/delfimarime/sauron/cli/internal/engine/language"
	"github.com/delfimarime/sauron/cli/internal/engine/orchestrator"
	"github.com/delfimarime/sauron/cli/internal/usecase"
	usecasemock "github.com/delfimarime/sauron/cli/internal/usecase/mock"
)

// TestNewRunCmd drives the command from its flags to its output, through the real
// graph on the operating system's filesystem.
func TestNewRunCmd(t *testing.T) {
	w := newWorkspace(t)
	tests := []struct {
		name      string
		args      []string
		want      []string
		wantFiles []string
		wantErr   string
	}{
		{
			name:      "writes each scenario's log and fails with the skeleton engine",
			args:      []string{"--config", w.cfg, "--set", "log.level=error", "--output-dir", w.logs, w.book},
			want:      []string{"book smoke (" + w.book + "): failed", executor.ErrNotImplemented.Error()},
			wantFiles: []string{filepath.Join(w.logs, "smoke", "deploy", "Deploy-waits.log")},
			wantErr:   errScenariosFailed.Error(),
		},
		{name: "needs a path", wantErr: "accepts 1 arg(s), received 0"},
		{name: "takes one path", args: []string{w.book, w.book}, wantErr: "accepts 1 arg(s), received 2"},
		{name: "a missing configuration file fails", args: []string{"--config", "/absent.yaml", w.book}, wantErr: "config: read /absent.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := NewRunCmd(build)

			// Act
			out, err := execute(t, c, tt.args...)

			// Assert
			assert.ErrorContains(t, err, tt.wantErr)
			for _, want := range tt.want {
				assert.Contains(t, out, want)
			}
			for _, f := range tt.wantFiles {
				assert.FileExists(t, f)
			}
		})
	}
}

// TestNewRunCmdConfiguration checks run declares the credentials: it fails without the
// repository's token, with one error line.
func TestNewRunCmdConfiguration(t *testing.T) {
	w := newWorkspace(t)
	noToken := newTokenlessConfig(t)
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "no repository token", args: []string{"--config", noToken, w.book}, wantErr: "config: invalid: repository: a token is required: set repository.token, --repository-token or the REPOSITORY_TOKEN environment variable"},
		{name: "a bad override", args: []string{"--set", "no-equals", w.book}, wantErr: `config: override "no-equals" is not key=value`},
		{name: "a malformed configuration", args: []string{"--repository-kind", "bitbucket", w.book}, wantErr: `config: invalid: repository: kind "bitbucket" is not gitlab or github`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := NewRunCmd(build)
			c.SilenceUsage = true

			// Act
			_, errOut, err := executeWithErr(t, c, tt.args...)

			// Assert
			assertOneLineError(t, errOut, err, tt.wantErr)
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
	passed := &usecase.RunResult{Units: []orchestrator.UnitResult{{Unit: book, Scenarios: []executor.ScenarioResult{
		{Scenario: scenario("deploys"), Outcome: executor.OutcomePassed},
	}}}}
	tests := []struct {
		name     string
		result   *usecase.RunResult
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
			result: &usecase.RunResult{Units: []orchestrator.UnitResult{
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
			req := usecase.RunRequest{Paths: []string{"books/smoke"}}
			uc := &usecasemock.MockBasedUseCase[usecase.RunRequest, *usecase.RunResult]{}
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
