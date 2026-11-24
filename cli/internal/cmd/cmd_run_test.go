package cmd

import (
	"os"
	"path/filepath"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/service"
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
		wantErr   error
		wantMsg   string
	}{
		{
			name:      "writes each scenario's log and fails on an undefined step",
			args:      []string{"--config", w.cfg, "--set", "log.level=error", "--output-dir", w.logs, w.book},
			want:      []string{"feature " + filepath.Join(w.book, "deploy.feature") + ": failed", service.ErrNotImplemented.Error()},
			wantFiles: []string{filepath.Join(w.logs, "smoke", "deploy", "Deploy-waits.log")},
			wantErr:   errScenariosFailed,
		},
		{name: "needs a path", wantMsg: "accepts 1 arg(s), received 0"},
		{name: "takes one path", args: []string{w.book, w.book}, wantMsg: "accepts 1 arg(s), received 2"},
		{name: "a missing configuration file fails", args: []string{"--config", "/absent.yaml", w.book}, wantMsg: "config: read /absent.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := NewRunCmd(build)

			// Act
			out, err := execute(t, c, tt.args...)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			}
			assert.ErrorContains(t, err, tt.wantMsg)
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
func TestNewRunCmdIgnoresUnusableMavenSettingsWithoutAMavenStep(t *testing.T) {
	// Arrange
	w := newWorkspace(t)
	home := t.TempDir()
	settings := filepath.Join(home, ".m2", "settings.xml")
	require.NoError(t, os.MkdirAll(filepath.Dir(settings), 0o755))
	require.NoError(t, os.WriteFile(settings, []byte(`<settings>
  <mirrors><mirror><id>corp</id><mirrorOf>*</mirrorOf><url>https://repo.corp.example/maven</url></mirror></mirrors>
  <servers><server><id>corp</id><username>me</username><password>{COQLCE6DU6GtcS5P=}</password></server></servers>
</settings>`), 0o600))
	t.Setenv("HOME", home)

	// Act
	_, err := execute(t, NewRunCmd(build), "--config", w.cfg, w.book)

	// Assert
	assert.ErrorIs(t, err, errScenariosFailed)
}

func TestNewRunCmdConfiguration(t *testing.T) {
	w := newWorkspace(t)
	noToken := newTokenlessConfig(t)
	tests := []struct {
		name    string
		args    []string
		wantMsg string
	}{
		{name: "no repository token", args: []string{"--config", noToken, w.book}, wantMsg: "config: invalid: repository: a token is required: set repository.token, --repository-token or the REPOSITORY_TOKEN environment variable"},
		{name: "a bad override", args: []string{"--set", "no-equals", w.book}, wantMsg: `config: override "no-equals" is not key=value`},
		{name: "a malformed configuration", args: []string{"--repository-kind", "bitbucket", w.book}, wantMsg: `config: invalid: repository: kind "bitbucket" is not gitlab or github`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := NewRunCmd(build)
			c.SilenceUsage = true

			// Act
			_, errOut, err := executeWithErr(t, c, tt.args...)

			// Assert
			assertOneLineError(t, errOut, err, tt.wantMsg)
		})
	}
}

func TestRunWith(t *testing.T) {
	scenario := func(name string) service.Scenario {
		return service.Scenario{
			Source: service.Source{Path: "books/smoke/a.feature"},
			Pickle: &messages.Pickle{Name: name, Location: &messages.Location{Line: 3}},
		}
	}
	smoke := service.Source{Path: "books/smoke/a.feature", Book: "smoke"}
	passed := &usecase.RunResult{Features: []service.FeatureResult{{Source: smoke, Scenarios: []service.ScenarioResult{
		{Scenario: scenario("deploys"), Outcome: service.OutcomePassed},
	}}}}
	tests := []struct {
		name     string
		result   *usecase.RunResult
		err      error
		writeErr error
		want     []string
		wantErr  error
		wantMsg  string
	}{
		{
			name:   "every feature file passed",
			result: passed,
			want:   []string{"feature books/smoke/a.feature: passed\n", "  passed   books/smoke/a.feature:3 deploys\n"},
		},
		{
			name: "a failed scenario fails its feature file and the command",
			result: &usecase.RunResult{Features: []service.FeatureResult{
				{Source: smoke, Scenarios: []service.ScenarioResult{
					{Scenario: scenario("deploys"), Outcome: service.OutcomePassed},
					{Scenario: scenario("waits"), Outcome: service.OutcomeErrored, Err: service.ErrNotImplemented},
				}},
				{Source: service.Source{Path: "books/smoke/b.feature", Book: "smoke"}, Scenarios: []service.ScenarioResult{{Scenario: scenario("x"), Outcome: service.OutcomePassed}}},
			}},
			want:    []string{"feature books/smoke/a.feature: failed\n", "waits: executor: step not implemented\n", "feature books/smoke/b.feature: passed\n"},
			wantErr: errScenariosFailed,
		},
		{name: "use case error", err: errBoom, wantErr: errBoom},
		{name: "an output that cannot be written", result: passed, writeErr: errWrite, wantErr: errWrite, wantMsg: "print result"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := usecase.RunRequest{Path: "books/smoke"}
			uc := &usecasemock.MockBasedUseCase[usecase.RunRequest, *usecase.RunResult]{}
			uc.On("Execute", mock.Anything, req).Return(tt.result, tt.err).Once()
			out, written := newWriter(t, tt.writeErr)

			// Act
			err := runWith(t.Context(), out, uc, req)

			// Assert
			uc.AssertExpectations(t)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
			} else {
				require.NoError(t, err)
			}
			for _, w := range tt.want {
				assert.Contains(t, written.String(), w)
			}
		})
	}
}
