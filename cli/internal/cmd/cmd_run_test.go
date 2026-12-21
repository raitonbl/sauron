package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	usecasemock "github.com/raitonbl/sauron/cli/internal/app/usecase/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	"github.com/raitonbl/sauron/cli/pkg/event"
	"github.com/raitonbl/sauron/cli/pkg/fs"
)

func TestNewRunCmd(t *testing.T) {
	w := newWorkspace(t)
	report := filepath.Join(t.TempDir(), "report")
	tests := []struct {
		name       string
		args       []string
		wantErrOut []string
		wantOut    []string
		wantSuffix string
		wantFiles  []string
		wantErr    error
		wantMsg    string
	}{
		{
			name:       "a failing scenario writes its line, the closing output and the report",
			args:       []string{"--config", w.cfg, "--set", "log.level=error", w.project, report},
			wantErrOut: []string{`(?m)^sauron: RUNNING  1 scenario in 1 feature$`, `(?m)^FAILED +Deploy waits  .*deploy\.feature:2  1/1  \S+$`},
			wantOut:    []string{"sauron: FAILED  0 passed, 1 failed  "},
			wantSuffix: "\nReport: " + report + "\n",
			wantFiles:  []string{"overview.yaml", "smoke/deploy/Deploy-waits/scenario.yaml", "smoke/deploy/Deploy-waits/bdd.txt"},
			wantErr:    errScenariosFailed,
		},
		{name: "a missing configuration file fails", args: []string{"--config", "/absent.yaml", w.project, report}, wantMsg: "config: read /absent.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := newRunCmd(build, newOptions(nil))
			c.SilenceUsage = true

			// Act
			r := executeWithErrOut(t, c, tt.args...)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, r.err, tt.wantErr)
			}
			assert.ErrorContains(t, r.err, tt.wantMsg)
			for _, want := range tt.wantErrOut {
				assert.Regexp(t, want, r.errOut)
			}
			for _, want := range tt.wantOut {
				assert.Contains(t, r.out, want)
			}
			assert.True(t, strings.HasSuffix(r.out, tt.wantSuffix), "ends with %q:\n%s", tt.wantSuffix, r.out)
			for _, f := range tt.wantFiles {
				assert.FileExists(t, filepath.Join(report, filepath.FromSlash(f)))
			}
		})
	}
}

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
		wantAs     func(t *testing.T, err error)
	}{
		{
			name:       "writes the report to the second argument, created, and names it last",
			args:       []string{"--config", w.cfg, w.project, report},
			want:       []string{"sauron: FAILED  0 passed, 1 failed  "},
			wantSuffix: "\nReport: " + report + "\n",
			wantFiles:  []string{"overview.yaml", "smoke/deploy/Deploy-waits/scenario.yaml", "smoke/deploy/Deploy-waits/bdd.txt"},
			wantErr:    errScenariosFailed,
		},
		{
			name:    "a report directory that is not empty is refused before anything runs",
			args:    []string{"--config", w.cfg, w.project, full},
			wantErr: fs.ErrDirNotEmpty,
			wantMsg: "run: report directory " + full + ": not empty",
			wantAs: func(t *testing.T, err error) {
				var conflict *model.ConflictError
				assert.ErrorAs(t, err, &conflict)
			},
		},
		{name: "an empty report directory is refused before anything runs", args: []string{"--config", w.cfg, w.project, ""}, wantErr: errNoReportDir, wantMsg: "<report-dir> is empty"},
		{name: "needs a path", wantMsg: "accepts between 1 and 2 arg(s), received 0"},
		{name: "takes two arguments at most", args: []string{w.project, unused, unused}, wantMsg: "accepts between 1 and 2 arg(s), received 3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := newRunCmd(build, newOptions(nil))
			// As under the root command, which silences the usage.
			c.SilenceUsage = true

			// Act
			out, err := executeCommand(t, c, tt.args...)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			}
			assert.ErrorContains(t, err, tt.wantMsg)
			if tt.wantAs != nil {
				tt.wantAs(t, err)
			}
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

func TestNewRunCmdFlags(t *testing.T) {
	// Arrange
	c := newRunCmd(build, newOptions(nil))
	var got []string

	// Act
	c.Flags().VisitAll(func(f *pflag.Flag) { got = append(got, f.Name) })

	// Assert
	assert.ElementsMatch(t, []string{"config", "home", "set", "repository-kind", "repository-url", "repository-token", "engine", "parameter", "name", "refresh", "concurrency", "type", "ref", "sub-path", "scenario"}, got)
	assert.Equal(t, "1m0s", c.Flags().Lookup("refresh").DefValue)
	assert.Equal(t, "1", c.Flags().Lookup("concurrency").DefValue)
	assert.Equal(t, "local", c.Flags().Lookup("type").DefValue)
}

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
	_, err := executeCommand(t, newRunCmd(build, newOptions(nil)), "--config", w.cfg, w.project, filepath.Join(t.TempDir(), "report"))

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
		{name: "no repository token", args: []string{"--config", noToken, w.project, unused}, wantMsg: "config: invalid: repository: a token is required: set repository.token, --repository-token or the SAURON_REPOSITORY_TOKEN environment variable"},
		{name: "a bad override", args: []string{"--set", "no-equals", w.project, unused}, wantMsg: `config: override "no-equals" is not key=value`},
		{name: "a malformed configuration", args: []string{"--repository-kind", "bitbucket", w.project, unused}, wantMsg: `config: invalid: repository: kind "bitbucket" is not gitlab or github`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := newRunCmd(build, newOptions(nil))
			c.SilenceUsage = true

			// Act
			r := executeWithErrOut(t, c, tt.args...)

			// Assert
			assertOneLineError(t, r.errOut, r.err, tt.wantMsg)
		})
	}
}

func TestNewRunCmdNeedsAnEngine(t *testing.T) {
	// Arrange
	w := newWorkspace(t)
	cfg := writeConfig(t, specGitLab+"    token: t\n")
	report := filepath.Join(t.TempDir(), "report")
	c := newRunCmd(build, newOptions(nil))
	c.SilenceUsage = true

	// Act
	r := executeWithErrOut(t, c, "--config", cfg, w.project, report)

	// Assert
	assertOneLineError(t, r.errOut, r.err, "engine: none is configured")
	assert.NoDirExists(t, report)
}

func TestNewRunCmdRefusesAProjectsParametersBeforeAnyScenario(t *testing.T) {
	// Arrange
	w := newWorkspace(t)
	require.NoError(t, os.WriteFile(filepath.Join(w.project, "deploy.feature"), []byte("Feature: x\n  Scenario: Deploy waits\n    Given the project \"{{ .Parameters.project }}-{{ .Parameters.stage }}\"\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(w.project, "index.yaml"), []byte("apiVersion: sauron.raitonbl.github.io/v1\nkind: Project\nspec:\n  parameters:\n    stage: {type: string, enum: [dev, prod]}\n    project: {type: string, default: group/x}\n"), 0o600))
	report := filepath.Join(t.TempDir(), "report")
	c := newRunCmd(build, newOptions(nil))
	c.SilenceUsage = true

	// Act
	r := executeWithErrOut(t, c, "--config", w.cfg, "--parameter", "stage=qa", w.project, report)

	// Assert
	assertOneLineError(t, r.errOut, r.err, "the run cannot start: parameters.stage: not one of dev, prod")
	assert.False(t, (KindOf(r.err) == KindUsage))
	assert.Empty(t, r.out)
	assert.NoDirExists(t, report)
}

func TestNewRunCmdRefusesAnInvalidProject(t *testing.T) {
	// Arrange
	w := newWorkspace(t)
	require.NoError(t, os.WriteFile(filepath.Join(w.project, "deploy.feature"), []byte("Feature: x\n  Scenario: Deploy waits\n    Given a sentence nobody wrote\n"), 0o600))
	report := filepath.Join(t.TempDir(), "report")
	c := newRunCmd(build, newOptions(nil))
	c.SilenceUsage = true

	// Act
	r := executeWithErrOut(t, c, "--config", w.cfg, w.project, report)

	// Assert
	require.ErrorIs(t, r.err, errInvalidFeatures)
	assert.True(t, strings.HasPrefix(r.errOut, "INVALID\n"), r.errOut)
	assert.Contains(t, r.errOut, "deploy.feature:3 UNDEFINED-STEP ")
	assert.NotContains(t, r.errOut, "RUNNING")
	assert.NotContains(t, r.errOut, "FAILED")
	assert.Empty(t, r.out)
	assert.NoDirExists(t, report)
}

func TestNewRunCmdOutputChannels(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
	}{
		{name: "an interactive terminal", env: map[string]string{"TERM": "xterm", "CI": ""}},
		{name: "a CI with a dumb terminal", env: map[string]string{"TERM": "dumb", "CI": "true"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if tt.env["CI"] == "" {
				require.NoError(t, os.Unsetenv("CI"))
			}
			w := newWorkspace(t)
			report := filepath.Join(t.TempDir(), "report")
			c := newRunCmd(build, newOptions(nil))
			c.SilenceUsage = true

			// Act
			r := executeWithErrOut(t, c, "--config", w.cfg, w.project, report)

			// Assert
			require.ErrorIs(t, r.err, errScenariosFailed)
			for _, s := range []string{r.out, r.errOut} {
				assert.NotContains(t, s, "\x1b")
				assert.NotContains(t, s, "\r")
			}
			assert.Regexp(t, `(?m)^FAILED +Deploy waits  `, r.errOut)
			assert.NotContains(t, r.out, "Deploy waits")
			lines := strings.Split(strings.TrimSuffix(r.out, "\n"), "\n")
			assert.Equal(t, "Report: "+report, lines[len(lines)-1])
		})
	}
}

func TestNewRunCmdConcurrency(t *testing.T) {
	w := newWorkspace(t)
	tests := []struct {
		name    string
		flags   []string
		wantErr error
		wantMsg string
	}{
		{name: "two at once runs", flags: []string{"--concurrency", "2"}, wantErr: errScenariosFailed},
		{name: "zero is refused", flags: []string{"--concurrency", "0"}, wantMsg: "concurrency"},
		{name: "more than the machine's CPUs is refused", flags: []string{"--concurrency", strconv.Itoa(runtime.GOMAXPROCS(0) + 1)}, wantMsg: "concurrency"},
		{name: "a refresh of zero is refused", flags: []string{"--refresh", "0"}, wantMsg: errRefreshNotPositive.Error()},
		{name: "a negative refresh is refused", flags: []string{"--refresh", "-1s"}, wantMsg: errRefreshNotPositive.Error()},
		{name: "a refresh of five minutes is accepted", flags: []string{"--refresh", "5m"}, wantErr: errScenariosFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			report := filepath.Join(t.TempDir(), "report")
			c := newRunCmd(build, newOptions(nil))
			c.SilenceUsage = true
			args := append([]string{"--config", w.cfg}, tt.flags...)

			// Act
			r := executeWithErrOut(t, c, append(args, w.project, report)...)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, r.err, tt.wantErr)
				assert.DirExists(t, report)
				return
			}
			assertOneLineError(t, r.errOut, r.err, tt.wantMsg)
			assert.NoDirExists(t, report)
		})
	}
}

func TestRunWith(t *testing.T) {
	a := printerScenario(3, "deploys")
	const id = "01JDZ8AAAAAAAAAAAAAAAAAAAA"
	passed := executionusecase.RunResult{ExecutionID: id, FinalState: model.ExecutionStateComplete}
	failed := executionusecase.RunResult{ExecutionID: id, FinalState: model.ExecutionStateFailed}
	errored := executionusecase.RunResult{ExecutionID: id, FinalState: model.ExecutionStateErrored}
	ok := &executionusecase.ValidateResult{State: "OK"}
	invalid := &executionusecase.ValidateResult{State: "INVALID", Feature: []executionusecase.ValidateFeature{
		{Path: "books/smoke/a.feature", Problem: []executionusecase.ValidateProblem{{Type: "UNDEFINED-STEP", Line: 4, Reason: "no sentence matches"}}},
	}}
	finish := func(o model.Outcome) func(func(model.Event)) {
		return func(publish func(model.Event)) {
			publish(printerRunStarted(a))
			publish(scenarioStartedEvent(a, 0))
			time.Sleep(48 * time.Second)
			publish(printerScenarioFinished(a, o, 48*time.Second))
			publish(model.RunFinishedEvent{At: epochPlus(48 * time.Second)})
		}
	}
	const startLine = "sauron: RUNNING  1 scenario in 1 feature\n"

	tests := []runWithCase{
		{
			name:       "every scenario passed",
			validation: ok, events: finish(model.OutcomePassed), result: passed,
			wantOut:    "sauron: COMPLETE  1 passed, 0 failed  48s\nExecution: 01JDZ8AAAAAAAAAAAAAAAAAAAA\nReport: out\n",
			wantErrOut: startLine + "PASSED     deploys  books/smoke/a.feature:3  1/1  48s\n",
		},
		{
			name:       "a failed execution fails the command",
			validation: ok, events: finish(model.OutcomeFailed), result: failed,
			wantOut:    "sauron: FAILED  0 passed, 1 failed  48s\nExecution: 01JDZ8AAAAAAAAAAAAAAAAAAAA\nReport: out\n",
			wantErrOut: startLine + "FAILED     deploys  books/smoke/a.feature:3  1/1  48s\n",
			wantErr:    errScenariosFailed,
		},
		{
			name:       "an errored execution with no error errors the command",
			validation: ok, events: finish(model.OutcomeFailed), result: errored,
			wantOut:    "sauron: FAILED  0 passed, 1 failed  48s\nExecution: 01JDZ8AAAAAAAAAAAAAAAAAAAA\nReport: out\n",
			wantErrOut: startLine + "FAILED     deploys  books/smoke/a.feature:3  1/1  48s\n",
			wantErr:    errRunErrored,
		},
		{
			name:       "a run that failed after it started prints the closing output",
			validation: ok, events: finish(model.OutcomeFailed), result: failed, runErr: errBoom,
			wantOut:    "sauron: FAILED  0 passed, 1 failed  48s\nExecution: 01JDZ8AAAAAAAAAAAAAAAAAAAA\nReport: out\n",
			wantErrOut: startLine + "FAILED     deploys  books/smoke/a.feature:3  1/1  48s\n",
			wantErr:    errBoom,
		},
		{
			name:       "a run that failed before it started prints nothing",
			validation: ok, runErr: errBoom,
			wantErr: errBoom,
		},
		{
			name:       "the closing output cannot be written",
			validation: ok, events: finish(model.OutcomePassed), result: passed, writeErr: errWrite,
			wantErrOut: startLine + "PASSED     deploys  books/smoke/a.feature:3  1/1  48s\n",
			wantErr:    errWrite, wantMsg: "print result",
		},
		{
			name:       "an INVALID project prints the validation and runs nothing",
			validation: invalid, noRun: true,
			wantErrOut: "INVALID\nbooks/smoke/a.feature:4 UNDEFINED-STEP no sentence matches\n",
			wantErr:    errInvalidFeatures,
		},
		{
			name:        "a validation that fails runs nothing",
			validateErr: errBoom, noRun: true,
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, tt.run)
	}
}

type runWithCase struct {
	name        string
	validation  *executionusecase.ValidateResult
	validateErr error
	events      func(publish func(model.Event))
	result      executionusecase.RunResult
	runErr      error
	noRun       bool
	writeErr    error
	wantOut     string
	wantErrOut  string
	wantErr     error
	wantMsg     string
}

func (tt runWithCase) run(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		req := executionusecase.RunRequest{Path: "books/smoke", ReportDirectory: "out"}
		validate := &usecasemock.MockBasedUseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]{}
		validate.On("Execute", mock.Anything, executionusecase.ValidateRequest{}).Return(tt.validation, tt.validateErr).Once()
		run := &usecasemock.MockBasedUseCase[executionusecase.RunRequest, executionusecase.RunResult]{}
		if !tt.noRun {
			expectRun(run, req, tt.events).Return(tt.result, tt.runErr).Once()
		}
		deps := runDeps{Validate: validate, Run: run, Mask: config.NewSecretMask(config.Configuration{})}
		out, written := newWriter(t, tt.writeErr)
		var errOut bytes.Buffer

		// Act
		err := runWith(t.Context(), out, &errOut, deps, req, time.Minute)

		// Assert
		validate.AssertExpectations(t)
		run.AssertExpectations(t)
		if tt.noRun {
			run.AssertNotCalled(t, "Execute", mock.Anything, mock.Anything)
		}
		assertErr(t, err, tt.wantErr, tt.wantMsg)
		if tt.writeErr == nil {
			assert.Equal(t, tt.wantOut, written.String())
		}
		assert.Equal(t, tt.wantErrOut, errOut.String())
	})
}

// TMPDIR names the folder os.MkdirTemp uses, so the test sees every report folder runWith made.
func TestRunWithMakesATemporaryReportDirectory(t *testing.T) {
	a := printerScenario(3, "deploys")
	ok := &executionusecase.ValidateResult{State: "OK"}
	invalid := &executionusecase.ValidateResult{State: "INVALID", Feature: []executionusecase.ValidateFeature{
		{Path: "books/smoke/a.feature", Problem: []executionusecase.ValidateProblem{{Type: "UNDEFINED-STEP", Line: 4, Reason: "no sentence matches"}}},
	}}
	finished := func(publish func(model.Event)) {
		publish(printerRunStarted(a))
		publish(scenarioStartedEvent(a, 0))
		publish(printerScenarioFinished(a, model.OutcomePassed, time.Second))
		publish(model.RunFinishedEvent{At: epochPlus(time.Second)})
	}
	tests := []struct {
		name        string
		validation  *executionusecase.ValidateResult
		events      func(publish func(model.Event))
		runErr      error
		noRun       bool
		wantFolders int
		wantOut     string
		wantErrOut  string
		wantErr     error
	}{
		{
			name:       "a run that started keeps the folder and names it before and after",
			validation: ok, events: finished, wantFolders: 1,
			wantOut:    `Report: .*/sauron-report-\d+\n$`,
			wantErrOut: `^Report: .*/sauron-report-\d+\nsauron: RUNNING`,
		},
		{
			name:       "a run that never started removes the folder it announced",
			validation: ok, runErr: errBoom,
			wantOut:    `^$`,
			wantErrOut: `^Report: .*/sauron-report-\d+\n$`,
			wantErr:    errBoom,
		},
		{
			name:       "an INVALID project makes no folder",
			validation: invalid, noRun: true,
			wantOut:    `^$`,
			wantErrOut: `^INVALID\n`,
			wantErr:    errInvalidFeatures,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				validate := &usecasemock.MockBasedUseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]{}
				validate.On("Execute", mock.Anything, mock.Anything).Return(tt.validation, nil).Once()
				run := &usecasemock.MockBasedUseCase[executionusecase.RunRequest, executionusecase.RunResult]{}
				if !tt.noRun {
					inTmp := mock.MatchedBy(func(r executionusecase.RunRequest) bool { return filepath.Dir(r.ReportDirectory) == tmp })
					run.On("Execute", mock.Anything, inTmp).Run(func(args mock.Arguments) {
						if tt.events != nil {
							publishToObservers(args.Get(1).(executionusecase.RunRequest).Observers, tt.events)
						}
					}).Return(executionusecase.RunResult{FinalState: model.ExecutionStateComplete}, tt.runErr).Once()
				}
				cfg := config.Configuration{EnvPrefix: "SAURON"}
				deps := runDeps{Validate: validate, Run: run, Mask: config.NewSecretMask(cfg), Cfg: cfg}
				var out, errOut bytes.Buffer

				// Act
				err := runWith(t.Context(), &out, &errOut, deps, executionusecase.RunRequest{Path: "books/smoke"}, time.Minute)

				// Assert
				run.AssertExpectations(t)
				assertErr(t, err, tt.wantErr, "")
				folders, globErr := filepath.Glob(filepath.Join(tmp, "sauron-report-*"))
				require.NoError(t, globErr)
				assert.Len(t, folders, tt.wantFolders)
				assert.Regexp(t, tt.wantOut, out.String())
				assert.Regexp(t, tt.wantErrOut, errOut.String())
			})
		})
	}
}

func expectRun(run *usecasemock.MockBasedUseCase[executionusecase.RunRequest, executionusecase.RunResult], req executionusecase.RunRequest, events func(publish func(model.Event))) *mock.Call {
	carriesTheObserver := mock.MatchedBy(func(r executionusecase.RunRequest) bool {
		return len(r.Observers) == 1 && r.Path == req.Path && r.ReportDirectory == req.ReportDirectory && r.Drain == nil
	})
	return run.On("Execute", mock.Anything, carriesTheObserver).Run(func(args mock.Arguments) {
		if events != nil {
			publishToObservers(args.Get(1).(executionusecase.RunRequest).Observers, events)
		}
	})
}

func publishToObservers(observers []service.Observer, events func(publish func(model.Event))) {
	bus := event.New[model.Event]()
	global := pond.NewPool(0, pond.WithoutPanicRecovery())
	for _, o := range observers {
		if _, err := bus.Attach(global.Go, o); err != nil {
			panic(err)
		}
	}
	events(func(e model.Event) { bus.Publish(e) })
	bus.Close()
	bus.Wait()
}

func assertErr(t *testing.T, err, wantErr error, wantMsg string) {
	t.Helper()
	if wantErr == nil {
		require.NoError(t, err)
		return
	}
	require.ErrorIs(t, err, wantErr)
	assert.ErrorContains(t, err, wantMsg)
}

var heartbeatLine = regexp.MustCompile(`(?m)^sauron: RUNNING  \d+ running`)

func TestRunWithHeartbeatEndsWithTheRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		a := printerScenario(3, "deploys")
		validate := &usecasemock.MockBasedUseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]{}
		validate.On("Execute", mock.Anything, mock.Anything).Return(&executionusecase.ValidateResult{State: "OK"}, nil)
		run := &usecasemock.MockBasedUseCase[executionusecase.RunRequest, executionusecase.RunResult]{}
		run.On("Execute", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			publishToObservers(args.Get(1).(executionusecase.RunRequest).Observers, func(publish func(model.Event)) {
				publish(printerRunStarted(a))
				publish(scenarioStartedEvent(a, 0))
				time.Sleep(90 * time.Second)
				publish(printerScenarioFinished(a, model.OutcomePassed, 90*time.Second))
				publish(model.RunFinishedEvent{})
			})
		}).Return(executionusecase.RunResult{FinalState: model.ExecutionStateComplete}, nil)
		deps := runDeps{Validate: validate, Run: run, Mask: config.NewSecretMask(config.Configuration{})}
		var out, errOut lockedBuffer

		// Act
		err := runWith(t.Context(), &out, &errOut, deps, executionusecase.RunRequest{Path: "p", ReportDirectory: "out"}, time.Minute)
		time.Sleep(10 * time.Minute)

		// Assert
		require.NoError(t, err)
		assert.Len(t, heartbeatLine.FindAllString(errOut.String(), -1), 1, errOut.String())
	})
}

func TestOutcomeError(t *testing.T) {
	tests := []struct {
		state    model.ExecutionState
		wantErr  error
		wantKind Kind
	}{
		{state: model.ExecutionStateFailed, wantErr: errScenariosFailed, wantKind: KindFailed},
		{state: model.ExecutionStateErrored, wantErr: errRunErrored, wantKind: KindErrored},
		{state: model.ExecutionStateStopped, wantErr: errRunCancelled, wantKind: KindCancelled},
	}
	for _, tt := range tests {
		t.Run(string(tt.state), func(t *testing.T) {
			// Act
			err := outcomeError(tt.state)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantKind, KindOf(err))
		})
	}
	assert.NoError(t, outcomeError(model.ExecutionStateComplete))
}
