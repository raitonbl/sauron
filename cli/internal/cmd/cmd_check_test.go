package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	usecasemock "github.com/raitonbl/sauron/cli/internal/app/usecase/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectservice "github.com/raitonbl/sauron/cli/internal/project/service"
)

func TestNewCheckCmd(t *testing.T) {
	w := newValidWorkspace(t)
	tests := []struct {
		name    string
		args    []string
		want    string
		wantErr error
		wantMsg string
	}{
		{name: "reports a valid project", args: []string{"--config", w.cfg, "--set", "log.level=error", "-d", w.project}, want: "OK\n"},
		{name: "reports a step no sentence matches", args: []string{"--config", w.cfg, "--set", "log.level=error", "-d", w.undefinedStepFeature}, want: "INVALID\nundefined.feature:3 UNDEFINED-STEP no sentence matches \"the moon is full\"\n", wantErr: errInvalidFeatures},
		{name: "needs -p or -d", wantMsg: "check takes one of -p <project> or -d <directory>"},
		{name: "takes no argument", args: []string{"-d", w.project, w.project}, wantMsg: "unknown command"},
		{name: "takes -p or -d, not both", args: []string{"-p", "x", "-d", w.project}, wantMsg: "check takes one of -p <project> or -d <directory>"},
		{name: "--parameter is unknown", args: []string{"--parameter", "a=b", "-d", w.project}, wantMsg: "unknown flag: --parameter"},
		{name: "--repository-url is unknown", args: []string{"--repository-url", "u", "-d", w.project}, wantMsg: "unknown flag: --repository-url"},
		{name: "a commit message that names a parameter fails when the configuration loads", args: []string{"--config", w.cfg, "--set", "repository.commit_message={{ .Parameters.token }}", "-d", w.project}, wantMsg: `config: invalid: repository.commit_message: runtime: dynamic value "{{ .Parameters.token }}": .Parameters.token: map has no entry for key "Parameters"`},
		{name: "a missing configuration file fails", args: []string{"--config", "/absent.yaml", "-d", w.project}, wantMsg: "config: read /absent.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := newCheckCmd(build, newOptions(nil))

			// Act
			out, err := executeCommand(t, c, tt.args...)

			// Assert
			switch {
			case tt.wantMsg != "":
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			case tt.wantErr != nil:
				assert.ErrorIs(t, err, tt.wantErr)
			default:
				assert.NoError(t, err)
			}
			assert.Contains(t, out, tt.want)
		})
	}
}

type validWorkspace struct {
	workspace
	undefinedStepFeature string
}

func newValidWorkspace(t *testing.T) validWorkspace {
	t.Helper()
	w := validWorkspace{workspace: newWorkspace(t)}
	require.NoError(t, os.WriteFile(filepath.Join(w.project, "deploy.feature"), []byte("Feature: x\n  Scenario: Deploy waits\n    When the workflow is started on the branch\n"), 0o600))
	w.undefinedStepFeature = filepath.Join(filepath.Dir(w.project), "undefined.feature")
	require.NoError(t, os.WriteFile(w.undefinedStepFeature, []byte("Feature: x\n  Scenario: y\n    Given the moon is full\n"), 0o600))
	return w
}

func TestNewCheckCmdConfiguration(t *testing.T) {
	w := newValidWorkspace(t)
	noToken := newTokenlessConfig(t)
	t.Run("no repository token", func(t *testing.T) {
		// Arrange
		c := newCheckCmd(build, newOptions(nil))

		// Act
		out, err := executeCommand(t, c, "--config", noToken, "-d", w.project)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "OK\n", out)
	})
	t.Run("a bad override", func(t *testing.T) {
		// Arrange
		c := newCheckCmd(build, newOptions(nil))
		c.SilenceUsage = true

		// Act
		r := executeWithErrOut(t, c, "--set", "no-equals", "-d", w.project)

		// Assert
		assertOneLineError(t, r.errOut, r.err, `config: override "no-equals" is not key=value`)
	})
	t.Run("no engine is configured", func(t *testing.T) {
		// Arrange
		c := newCheckCmd(build, newOptions(nil))
		c.SilenceUsage = true

		// Act
		r := executeWithErrOut(t, c, "--config", writeConfig(t, specGitLab), "-d", w.project)

		// Assert
		assertOneLineError(t, r.errOut, r.err, "engine: none is configured: declare one under engines")
	})
}

func TestCheckFlags(t *testing.T) {
	// Arrange
	c := newCheckCmd(build, newOptions(nil))
	var got []string

	// Act
	c.Flags().VisitAll(func(f *pflag.Flag) { got = append(got, f.Name) })

	// Assert
	assert.ElementsMatch(t, []string{"config", "home", "set", "engine", "server", "quiet", "verbose", "no-color", "project", "dir", "test"}, got)
}

func TestNewCheckCmdEngine(t *testing.T) {
	cfg := writeConfig(t, specTwoEngines)
	feature := filepath.Join(filepath.Dir(cfg), "mr.feature")
	require.NoError(t, os.WriteFile(feature, []byte("Feature: x\n  Scenario: y\n    When the workflow is started on the merge request\n"), 0o600))
	tests := []struct {
		name    string
		args    []string
		want    string
		wantErr error
		wantMsg string
	}{
		{name: "no --engine: the default engine, the repository's CI", args: []string{"--config", cfg}, want: "OK\n"},
		{name: "--engine selects a Git engine", args: []string{"--config", cfg, "--engine", "ci"}, want: "OK\n"},
		{name: "--engine selects Argo: the Git-only sentence is reported", args: []string{"--config", cfg, "--engine", "argo"}, want: "INVALID\n", wantErr: errInvalidFeatures},
		{name: "--engine names no configured engine", args: []string{"--config", cfg, "--engine", "jenkins"}, wantMsg: `engine "jenkins" is not configured`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := newCheckCmd(build, newOptions(nil))

			// Act
			out, err := executeCommand(t, c, append(tt.args, "-d", feature)...)

			// Assert
			switch {
			case tt.wantErr != nil:
				assert.ErrorIs(t, err, tt.wantErr)
			case tt.wantMsg != "":
				assert.ErrorContains(t, err, tt.wantMsg)
			default:
				assert.NoError(t, err)
			}
			assert.Contains(t, out, tt.want)
		})
	}
}

func TestValidateWith(t *testing.T) {
	valid := &executionusecase.ValidateResult{State: "OK", Feature: []executionusecase.ValidateFeature{{Path: "smoke/a.feature", NumberOfScenarios: 2}}}
	tests := []struct {
		name     string
		result   *executionusecase.ValidateResult
		err      error
		writeErr error
		want     string
		wantErr  error
		wantMsg  string
	}{
		{
			name:   "every feature file valid",
			result: valid,
			want:   "OK\n",
		},
		{
			name: "an invalid feature file makes the command invalid",
			result: &executionusecase.ValidateResult{State: "INVALID", Feature: []executionusecase.ValidateFeature{
				{Path: "smoke/a.feature", Problem: []executionusecase.ValidateProblem{{Type: "SYNTAX", Line: 3, Reason: "parser errors"}}},
			}},
			want:    "INVALID\nsmoke/a.feature:3 SYNTAX parser errors\n",
			wantErr: errInvalidFeatures,
		},
		{
			name: "each problem is one line",
			result: &executionusecase.ValidateResult{State: "INVALID", Feature: []executionusecase.ValidateFeature{
				{Path: "smoke/a.feature", NumberOfScenarios: 1, Problem: []executionusecase.ValidateProblem{
					{Type: "GROUP", Line: 4, Reason: "first"},
					{Type: "UNDEFINED-STEP", Line: 5, Reason: `no sentence matches "x"`},
				}},
			}},
			want:    "INVALID\nsmoke/a.feature:4 GROUP first\nsmoke/a.feature:5 UNDEFINED-STEP no sentence matches \"x\"\n",
			wantErr: errInvalidFeatures,
		},
		{name: "use case error", err: errBoom, wantErr: errBoom},
		{name: "an output that cannot be written", result: valid, writeErr: errWrite, wantErr: errWrite, wantMsg: "print validation"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := executionusecase.ValidateRequest{}
			uc := &usecasemock.MockBasedUseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]{}
			uc.On("Execute", mock.Anything, req).Return(tt.result, tt.err).Once()
			out, written := newWriter(t, tt.writeErr)

			// Act
			err := validateWith(t.Context(), out, uc, req)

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
	}
}

func TestNewCheckCmdFailedCloseAfterSuccessIsAFailure(t *testing.T) {
	// Arrange
	w := newValidWorkspace(t)
	c := newCheckCmd(build, optionsWith(func(o *options) {
		o.openLocal = func(path string, cfg config.Configuration) (*service.ProjectSource, error) {
			src, err := projectservice.OpenLocal(path, cfg)
			if err != nil {
				return nil, err
			}
			return service.NewProjectSource(src.Project, src.Root, func() error { return errors.New("worktree: cannot remove") }), nil
		}
	}))
	c.SilenceUsage = true

	// Act
	r := executeWithErrOut(t, c, "--config", w.cfg, "--set", "log.level=error", "-d", w.project)

	// Assert
	require.ErrorContains(t, r.err, "worktree: cannot remove")
	assert.Equal(t, KindErrored, KindOf(r.err), "the project was validated, so the command line was not at fault")
}
