package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/engine/language"
	"github.com/delfimarime/sauron/cli/internal/usecase"
	usecasemock "github.com/delfimarime/sauron/cli/internal/usecase/mock"
)

// TestNewValidateCmd drives the command from its flags to its output, through the real
// graph on the operating system's filesystem.
func TestNewValidateCmd(t *testing.T) {
	w := newWorkspace(t)
	tests := []struct {
		name    string
		args    []string
		want    string
		wantErr string
	}{
		{name: "reports a valid book", args: []string{"--config", w.cfg, "--set", "log.level=error", w.book}, want: "book smoke (" + w.book + "): valid"},
		{name: "needs a path", wantErr: "requires at least 1 arg(s)"},
		{name: "--parameter is unknown", args: []string{"--parameter", "a=b", w.book}, wantErr: "unknown flag: --parameter"},
		{name: "--repository-url is unknown", args: []string{"--repository-url", "u", w.book}, wantErr: "unknown flag: --repository-url"},
		{name: "a missing configuration file fails", args: []string{"--config", "/absent.yaml", w.book}, wantErr: "config: read /absent.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := NewValidateCmd(build)

			// Act
			out, err := execute(t, c, tt.args...)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			assert.NoError(t, err)
			assert.Contains(t, out, tt.want)
		})
	}
}

// TestNewValidateCmdConfiguration checks validate declares no requirement, so a
// repository with no token is fine, and a bad configuration is one error line.
func TestNewValidateCmdConfiguration(t *testing.T) {
	w := newWorkspace(t)
	noToken := newTokenlessConfig(t)
	t.Run("no repository token", func(t *testing.T) {
		// Arrange
		c := NewValidateCmd(build)

		// Act
		out, err := execute(t, c, "--config", noToken, w.book)

		// Assert
		require.NoError(t, err)
		assert.Contains(t, out, "book smoke ("+w.book+"): valid")
	})
	t.Run("a bad override", func(t *testing.T) {
		// Arrange
		c := NewValidateCmd(build)
		c.SilenceUsage = true

		// Act
		_, errOut, err := executeWithErr(t, c, "--set", "no-equals", w.book)

		// Assert
		assertOneLineError(t, errOut, err, `config: override "no-equals" is not key=value`)
	})
}

// TestNewValidateCmdEngine checks the Git-only sentences against the engine --engine
// selects, or the default one.
func TestNewValidateCmdEngine(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "sauron.yaml")
	feature := filepath.Join(dir, "mr.feature")
	require.NoError(t, os.WriteFile(cfg, []byte(testConfigHeader+`spec:
  repository:
    kind: gitlab
    url: https://gitlab.local
    token: t
  engines:
    ci:
      $ref: repository
      default: true
    argo:
      kind: argo-workflows
      url: https://argo.local
      namespace: ci
      refParameter: git-ref
`), 0o600))
	require.NoError(t, os.WriteFile(feature, []byte("Feature: x\n  Scenario: y\n    When the workflow is started on the merge request\n"), 0o600))
	tests := []struct {
		name    string
		args    []string
		want    string
		wantErr string
	}{
		{name: "no --engine: the default engine, the repository's CI", args: []string{"--config", cfg}, want: "valid"},
		{name: "--engine selects a Git engine", args: []string{"--config", cfg, "--engine", "ci"}, want: "valid"},
		{name: "--engine selects Argo: the Git-only sentence is reported", args: []string{"--config", cfg, "--engine", "argo"}, want: "invalid", wantErr: errInvalidFeatures.Error()},
		{name: "--engine names no configured engine", args: []string{"--config", cfg, "--engine", "jenkins"}, wantErr: `engine "jenkins" is not configured`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := NewValidateCmd(build)

			// Act
			out, err := execute(t, c, append(tt.args, feature)...)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}
			assert.Contains(t, out, tt.want)
		})
	}
}

func TestValidateWith(t *testing.T) {
	src := language.Source{Path: "books/smoke/a.feature"}
	valid := &usecase.ValidateResult{Units: []usecase.ValidateUnitReport{{Unit: book, Features: []usecase.ValidateFeatureReport{
		{Source: src, Scenarios: 2},
	}}}}
	tests := []struct {
		name     string
		result   *usecase.ValidateResult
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
			result: &usecase.ValidateResult{Units: []usecase.ValidateUnitReport{{Unit: feature, Features: []usecase.ValidateFeatureReport{
				{Source: src, Err: errors.New("parser errors")},
			}}}},
			want:    []string{"feature single.feature: invalid\n", "  invalid  books/smoke/a.feature: parser errors\n"},
			wantErr: errInvalidFeatures,
		},
		{
			name: "each line of a joined error is indented under its feature",
			result: &usecase.ValidateResult{Units: []usecase.ValidateUnitReport{{Unit: feature, Features: []usecase.ValidateFeatureReport{
				{Source: src, Err: errors.Join(errors.New("first"), errors.New("second"))},
			}}}},
			want:    []string{"  invalid  books/smoke/a.feature: first\n           second\n"},
			wantErr: errInvalidFeatures,
		},
		{name: "use case error", err: errBoom, wantErr: errBoom},
		{name: "an output that cannot be written", result: valid, writeErr: errWrite, wantErr: errors.New("print report: broken pipe")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := usecase.ValidateRequest{Paths: []string{"books/smoke"}}
			uc := &usecasemock.MockBasedUseCase[usecase.ValidateRequest, *usecase.ValidateResult]{}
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
