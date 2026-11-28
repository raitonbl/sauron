package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/usecase"
	usecasemock "github.com/delfimarime/sauron/cli/internal/usecase/mock"
)

// TestNewValidateCmd drives the command from its flags to its output, through the real
// graph on the operating system's filesystem.
func TestNewValidateCmd(t *testing.T) {
	w := newValidWorkspace(t)
	tests := []struct {
		name    string
		args    []string
		want    string
		wantErr error
		wantMsg string
	}{
		{name: "reports a valid collection", args: []string{"--config", w.cfg, "--set", "log.level=error", w.collection}, want: "ok       smoke/deploy.feature (1 scenarios)"},
		{name: "reports a step no sentence matches", args: []string{"--config", w.cfg, "--set", "log.level=error", w.undefined}, want: "invalid  undefined.feature:\n         line 3: UNDEFINED-STEP no sentence matches \"the moon is full\"\n", wantErr: errInvalidFeatures},
		{name: "needs a path", wantMsg: "accepts 1 arg(s), received 0"},
		{name: "takes one path", args: []string{w.collection, w.collection}, wantMsg: "accepts 1 arg(s), received 2"},
		{name: "--parameter is unknown", args: []string{"--parameter", "a=b", w.collection}, wantMsg: "unknown flag: --parameter"},
		{name: "--repository-url is unknown", args: []string{"--repository-url", "u", w.collection}, wantMsg: "unknown flag: --repository-url"},
		{name: "a missing configuration file fails", args: []string{"--config", "/absent.yaml", w.collection}, wantMsg: "config: read /absent.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := NewValidateCmd(build)

			// Act
			out, err := execute(t, c, tt.args...)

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
	// undefined is a feature file, beside the collection, whose step no sentence matches.
	undefined string
}

// newValidWorkspace is newWorkspace whose collection's step is a sentence validate takes.
func newValidWorkspace(t *testing.T) validWorkspace {
	t.Helper()
	w := validWorkspace{workspace: newWorkspace(t)}
	require.NoError(t, os.WriteFile(filepath.Join(w.collection, "deploy.feature"), []byte("Feature: x\n  Scenario: Deploy waits\n    When the workflow is started on the branch\n"), 0o600))
	w.undefined = filepath.Join(filepath.Dir(w.collection), "undefined.feature")
	require.NoError(t, os.WriteFile(w.undefined, []byte("Feature: x\n  Scenario: y\n    Given the moon is full\n"), 0o600))
	return w
}

// TestNewValidateCmdConfiguration checks validate declares no requirement, so a
// repository with no token is fine, and a bad configuration is one error line.
func TestNewValidateCmdConfiguration(t *testing.T) {
	w := newValidWorkspace(t)
	noToken := newTokenlessConfig(t)
	t.Run("no repository token", func(t *testing.T) {
		// Arrange
		c := NewValidateCmd(build)

		// Act
		out, err := execute(t, c, "--config", noToken, w.collection)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, out, "ok       smoke/deploy.feature")
	})
	t.Run("a bad override", func(t *testing.T) {
		// Arrange
		c := NewValidateCmd(build)
		c.SilenceUsage = true

		// Act
		r := executeWithErr(t, c, "--set", "no-equals", w.collection)

		// Assert
		assertOneLineError(t, r.errOut, r.err, `config: override "no-equals" is not key=value`)
	})
}

// TestNewValidateCmdEngine checks the Git-only sentences against the engine --engine
// selects, or the default one.
func TestNewValidateCmdEngine(t *testing.T) {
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
		{name: "no --engine: the default engine, the repository's CI", args: []string{"--config", cfg}, want: "ok       "},
		{name: "--engine selects a Git engine", args: []string{"--config", cfg, "--engine", "ci"}, want: "ok       "},
		{name: "--engine selects Argo: the Git-only sentence is reported", args: []string{"--config", cfg, "--engine", "argo"}, want: "invalid  ", wantErr: errInvalidFeatures},
		{name: "--engine names no configured engine", args: []string{"--config", cfg, "--engine", "jenkins"}, wantMsg: `engine "jenkins" is not configured`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := NewValidateCmd(build)

			// Act
			out, err := execute(t, c, append(tt.args, feature)...)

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
	valid := &usecase.ValidateResult{State: usecase.ValidationOK, Feature: []usecase.ValidateFeature{{Path: "smoke/a.feature", NumberOfScenarios: 2}}}
	tests := []struct {
		name     string
		result   *usecase.ValidateResult
		err      error
		writeErr error
		want     []string
		wantErr  error
		wantMsg  string
	}{
		{
			name:   "every feature file valid",
			result: valid,
			want:   []string{"ok       smoke/a.feature (2 scenarios)\n"},
		},
		{
			name: "an invalid feature file makes the command invalid",
			result: &usecase.ValidateResult{State: usecase.ValidationInvalid, Feature: []usecase.ValidateFeature{
				{Path: "smoke/a.feature", Problem: []usecase.ValidateProblem{{Type: usecase.ProblemSyntax, Line: 3, Reason: "parser errors"}}},
			}},
			want:    []string{"invalid  smoke/a.feature:\n         line 3: SYNTAX parser errors\n"},
			wantErr: errInvalidFeatures,
		},
		{
			name: "each problem is one indented line under its feature",
			result: &usecase.ValidateResult{State: usecase.ValidationInvalid, Feature: []usecase.ValidateFeature{
				{Path: "smoke/a.feature", NumberOfScenarios: 1, Problem: []usecase.ValidateProblem{
					{Type: usecase.ProblemGroup, Line: 4, Reason: "first"},
					{Type: usecase.ProblemUndefinedStep, Line: 5, Reason: `no sentence matches "x"`},
				}},
			}},
			want:    []string{"invalid  smoke/a.feature:\n         line 4: GROUP first\n         line 5: UNDEFINED-STEP no sentence matches \"x\"\n"},
			wantErr: errInvalidFeatures,
		},
		{name: "use case error", err: errBoom, wantErr: errBoom},
		{name: "an output that cannot be written", result: valid, writeErr: errWrite, wantErr: errWrite, wantMsg: "print report"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := usecase.ValidateRequest{Path: "collections/smoke"}
			uc := &usecasemock.MockBasedUseCase[usecase.ValidateRequest, *usecase.ValidateResult]{}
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
			for _, w := range tt.want {
				assert.Contains(t, written.String(), w)
			}
		})
	}
}
