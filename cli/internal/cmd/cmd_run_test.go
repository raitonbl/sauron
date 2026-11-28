package cmd

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/spf13/pflag"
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
	report := filepath.Join(t.TempDir(), "report")
	tests := []struct {
		name      string
		args      []string
		want      []string
		wantFiles []string
		wantErr   error
		wantMsg   string
	}{
		{
			name:      "writes the report and fails on an undefined step",
			args:      []string{"--config", w.cfg, "--set", "log.level=error", w.collection, report},
			want:      []string{"Deploy waits", filepath.Join(w.collection, "deploy.feature") + ":2", "Undefined", "Failures:", "  Step 1/1: Given a", service.ErrNotImplemented.Error(), "1/1 scenarios   1 errored"},
			wantFiles: []string{filepath.Join(report, "smoke", "deploy", "Deploy-waits", "bdd.txt")},
			wantErr:   errScenariosFailed,
		},
		{name: "a missing configuration file fails", args: []string{"--config", "/absent.yaml", w.collection, report}, wantMsg: "config: read /absent.yaml"},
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

// TestNewRunCmdArguments takes the path and the report directory, through the real graph on
// the operating system's filesystem.
func TestNewRunCmdArguments(t *testing.T) {
	w := newWorkspace(t)
	report := filepath.Join(t.TempDir(), "report")
	full := filepath.Join(t.TempDir(), "full")
	require.NoError(t, os.MkdirAll(full, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(full, "old.txt"), []byte("kept"), 0o600))
	unused := filepath.Join(t.TempDir(), "unused")
	tests := []struct {
		name       string
		args       []string
		want       []string
		wantSuffix string
		wantFiles  []string
		wantErr    error
		wantMsg    string
	}{
		{
			name:       "writes the report to the second argument, created, and names it last",
			args:       []string{"--config", w.cfg, w.collection, report},
			want:       []string{"Deploy waits", "Undefined", "1/1 scenarios   1 errored"},
			wantSuffix: "\nReport: " + report + "\n",
			wantFiles:  []string{"overview.yaml", "smoke/deploy/Deploy-waits/overview.yaml", "smoke/deploy/Deploy-waits/bdd.txt"},
			wantErr:    errScenariosFailed,
		},
		{
			name:    "a report directory that is not empty is refused before anything runs",
			args:    []string{"--config", w.cfg, w.collection, full},
			wantErr: fs.ErrExist,
			wantMsg: "not empty",
		},
		{name: "an empty report directory is refused before anything runs", args: []string{"--config", w.cfg, w.collection, ""}, wantErr: errNoReportDir, wantMsg: "<report-dir> is empty"},
		{name: "needs a path and a report directory", wantMsg: "accepts 2 arg(s), received 0"},
		{name: "a path alone is not enough", args: []string{w.collection}, wantMsg: "accepts 2 arg(s), received 1"},
		{name: "takes two arguments only", args: []string{w.collection, unused, unused}, wantMsg: "accepts 2 arg(s), received 3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := NewRunCmd(build)
			// As under the root command, which silences the usage.
			c.SilenceUsage = true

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
			assert.True(t, strings.HasSuffix(out, tt.wantSuffix), "ends with %q:\n%s", tt.wantSuffix, out)
			for _, f := range tt.wantFiles {
				assert.FileExists(t, filepath.Join(report, filepath.FromSlash(f)))
			}
			kept, readErr := os.ReadFile(filepath.Join(full, "old.txt"))
			require.NoError(t, readErr)
			assert.Equal(t, "kept", string(kept))
			assert.NoDirExists(t, unused)
		})
	}
}

// TestNewRunCmdFlags pins run's whole flag set: the report directory is an argument, no flag.
func TestNewRunCmdFlags(t *testing.T) {
	// Arrange
	c := NewRunCmd(build)
	var got []string

	// Act
	c.Flags().VisitAll(func(f *pflag.Flag) { got = append(got, f.Name) })

	// Assert
	assert.ElementsMatch(t, []string{"config", "set", "repository-kind", "repository-url", "repository-token", "engine", "parameter", "progress"}, got)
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
	_, err := execute(t, NewRunCmd(build), "--config", w.cfg, w.collection, filepath.Join(t.TempDir(), "report"))

	// Assert
	assert.ErrorIs(t, err, errScenariosFailed)
}

func TestNewRunCmdConfiguration(t *testing.T) {
	w := newWorkspace(t)
	noToken := newTokenlessConfig(t)
	unused := filepath.Join(t.TempDir(), "report")
	tests := []struct {
		name    string
		args    []string
		wantMsg string
	}{
		{name: "no repository token", args: []string{"--config", noToken, w.collection, unused}, wantMsg: "config: invalid: repository: a token is required: set repository.token, --repository-token or the SAURON_REPOSITORY_TOKEN environment variable"},
		{name: "a bad override", args: []string{"--set", "no-equals", w.collection, unused}, wantMsg: `config: override "no-equals" is not key=value`},
		{name: "a malformed configuration", args: []string{"--repository-kind", "bitbucket", w.collection, unused}, wantMsg: `config: invalid: repository: kind "bitbucket" is not gitlab or github`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := NewRunCmd(build)
			c.SilenceUsage = true

			// Act
			r := executeWithErr(t, c, tt.args...)

			// Assert
			assertOneLineError(t, r.errOut, r.err, tt.wantMsg)
		})
	}
}

func TestRunWith(t *testing.T) {
	deploys := tableScenario("collections/smoke/a.feature", 3, "deploys", "db", "Given the service is up", "Then the service answers")
	waits := tableScenario("collections/smoke/a.feature", 9, "waits", "", "Given the service is up", "When the pipeline succeeds", "Then the service is down")
	rollsBack := tableScenario("collections/smoke/b.feature", 5, "rolls back", "", "Given a tag is pushed")
	passed := resultOf([]service.PlannedScenario{deploys},
		service.ScenarioResult{Scenario: deploys.Scenario, Outcome: service.OutcomePassed, Step: 2, Duration: 48 * time.Second},
	)
	mixed := resultOf([]service.PlannedScenario{deploys, waits, rollsBack},
		service.ScenarioResult{Scenario: deploys.Scenario, Outcome: service.OutcomePassed, Step: 2, Duration: 48 * time.Second},
		service.ScenarioResult{Scenario: waits.Scenario, Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonUndefined, Step: 2, Duration: 3 * time.Second, Err: service.ErrNotImplemented},
		service.ScenarioResult{Scenario: rollsBack.Scenario, Outcome: service.OutcomeSkipped, Reason: service.OutcomeReasonDrained, Err: errBoom},
	)
	unfinished := resultOf([]service.PlannedScenario{deploys})
	const (
		passedOutput = `NAME      FEATURE                         GROUP   STATUS      STEP   AGE
deploys   collections/smoke/a.feature:3   db      Passed      2/2    48s

1/1 scenarios   1 passed   48s
Report: out
`
		mixedOutput = `NAME         FEATURE                         GROUP    STATUS      STEP   AGE
deploys      collections/smoke/a.feature:3   db       Passed      2/2    48s
waits        collections/smoke/a.feature:9   <none>   Undefined   2/3    3s
rolls back   collections/smoke/b.feature:5   <none>   Skipped     0/1    -

Failures:
waits        collections/smoke/a.feature:9   <none>   Undefined   2/3    3s
  Step 2/3: When the pipeline succeeds
  Error:    executor: step not implemented

3/3 scenarios   1 passed, 1 errored, 1 skipped   12m04s
Report: out
`
	)
	tests := []struct {
		name     string
		result   *usecase.RunResult
		err      error
		took     time.Duration
		writeErr error
		want     string
		wantErr  error
		wantMsg  string
	}{
		{name: "every scenario passed", result: passed, took: 48 * time.Second, want: passedOutput},
		{name: "a failed scenario lists its failure and fails the command", result: mixed, took: 12*time.Minute + 4*time.Second, want: mixedOutput, wantErr: errScenariosFailed},
		{name: "a run that failed prints what ran, then fails", result: mixed, err: errBoom, took: 12*time.Minute + 4*time.Second, want: mixedOutput, wantErr: errBoom},
		{name: "a run that failed before any scenario prints nothing", err: errBoom, wantErr: errBoom},
		{name: "a run that failed before any scenario finished prints nothing", result: unfinished, err: errBoom, wantErr: errBoom},
		{name: "a run of no scenario prints its totals and its report", result: resultOf(nil), took: 3 * time.Second, want: "0/0 scenarios   3s\nReport: out\n"},
		{name: "an output that cannot be written", result: passed, writeErr: errWrite, wantErr: errWrite, wantMsg: "print result"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				req := usecase.RunRequest{Path: "collections/smoke", ReportDir: "out"}
				uc := &usecasemock.MockBasedUseCase[usecase.RunRequest, *usecase.RunResult]{}
				uc.On("Execute", mock.Anything, req).Run(func(mock.Arguments) { time.Sleep(tt.took) }).Return(tt.result, tt.err).Once()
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
				if tt.writeErr == nil {
					assert.Equal(t, tt.want, written.String())
				}
			})
		})
	}
}

func TestNewRunCmdProgress(t *testing.T) {
	w := newWorkspace(t)
	tests := []struct {
		name         string
		progress     []string
		wantErrOut   []string
		wantNoErrOut []string
		wantErr      error
		wantMsg      string
	}{
		{name: "append writes a row per change to stderr", progress: []string{"--progress", "append"}, wantErrOut: []string{"NAME", "Pending", "Undefined", "0/1 scenarios"}, wantErr: errScenariosFailed},
		{name: "live behaves as append where stderr is not a terminal", progress: []string{"--progress", "live"}, wantErrOut: []string{"NAME", "Pending", "Undefined"}, wantErr: errScenariosFailed},
		{name: "auto appends where stderr is not a terminal", wantErrOut: []string{"NAME", "Pending", "Undefined"}, wantErr: errScenariosFailed},
		{name: "none writes no progress", progress: []string{"--progress", "none"}, wantNoErrOut: []string{"NAME", "Pending"}, wantErr: errScenariosFailed},
		{name: "another mode is refused", progress: []string{"--progress", "bogus"}, wantMsg: `--progress "bogus"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := NewRunCmd(build)
			c.SilenceUsage = true
			args := append([]string{"--config", w.cfg, "--set", "log.level=error"}, tt.progress...)

			// Act
			r := executeWithErr(t, c, append(args, w.collection, filepath.Join(t.TempDir(), "report"))...)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, r.err, tt.wantErr)
			}
			assert.ErrorContains(t, r.err, tt.wantMsg)
			for _, want := range tt.wantErrOut {
				assert.Contains(t, r.errOut, want)
			}
			for _, no := range tt.wantNoErrOut {
				assert.NotContains(t, r.errOut, no)
			}
			assert.NotContains(t, r.errOut, "\x1b", "no ANSI byte")
		})
	}
}
