package gitlab

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

var everyScope = &gl.VariableFilter{EnvironmentScope: "*"}

func expectVariables(tc *mockedGitLab, variables ...*gl.ProjectVariable) {
	tc.variables.On("ListVariables", testProject.ID, mock.Anything, mock.Anything).Return(variables, &gl.Response{}, nil).Once()
}

func expectUpdate(tc *mockedGitLab, value string, protected bool) {
	want := &gl.UpdateProjectVariableOptions{Value: new(value), Protected: new(protected), Filter: everyScope}
	tc.variables.On("UpdateVariable", testProject.ID, "TARGET", want, mock.Anything).Return(&gl.ProjectVariable{}, &gl.Response{}, nil).Once()
}

func TestEngineProjectHasVariables(t *testing.T) {
	target := []service.Variable{{Name: "TARGET", Value: "staging"}}
	tests := []struct {
		name    string
		setup   func(tc *mockedGitLab)
		wantErr error
		wantMsg string
	}{
		{
			name: "a variable the project lacks is created plain, and deleted by the cleanup",
			setup: func(tc *mockedGitLab) {
				expectVariables(tc, &gl.ProjectVariable{Key: "OTHER", EnvironmentScope: "*"})
				want := &gl.CreateProjectVariableOptions{
					Key: new("TARGET"), Value: new("staging"), VariableType: new(gl.EnvVariableType),
					EnvironmentScope: new("*"), Protected: new(false), Masked: new(false),
				}
				tc.variables.On("CreateVariable", testProject.ID, want, mock.Anything).Return(&gl.ProjectVariable{}, &gl.Response{}, nil).Once()
				tc.variables.On("RemoveVariable", testProject.ID, "TARGET", &gl.RemoveProjectVariableOptions{Filter: everyScope}, mock.Anything).
					Return(&gl.Response{}, nil).Once()
			},
		},
		{
			name: "a plain variable is updated unprotected, and restored by the cleanup",
			setup: func(tc *mockedGitLab) {
				expectVariables(tc, &gl.ProjectVariable{Key: "TARGET", Value: "prod", Protected: true, EnvironmentScope: "*", VariableType: gl.EnvVariableType})
				expectUpdate(tc, "staging", false)
				expectUpdate(tc, "prod", true)
			},
		},
		{
			name: "a masked variable is refused, nothing changed",
			setup: func(tc *mockedGitLab) {
				expectVariables(tc, &gl.ProjectVariable{Key: "TARGET", Masked: true, EnvironmentScope: "*"})
			},
			wantErr: lifecycle.ErrVariableNotPlain,
			wantMsg: `gitlab: project variable "TARGET" is masked`,
		},
		{
			name: "a variable scoped to an environment is refused, nothing changed",
			setup: func(tc *mockedGitLab) {
				expectVariables(tc, &gl.ProjectVariable{Key: "TARGET", EnvironmentScope: "production"})
			},
			wantErr: lifecycle.ErrVariableNotPlain,
			wantMsg: "scoped to an environment",
		},
		{
			name: "the variables cannot be listed",
			setup: func(tc *mockedGitLab) {
				tc.variables.On("ListVariables", testProject.ID, mock.Anything, mock.Anything).Return(nil, nil, errBoom).Once()
			},
			wantErr: errBoom,
			wantMsg: "gitlab: project variables",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newEngine(t)
			tt.setup(tc)

			// Act
			_, err := api.ProjectHasVariables(t.Context(), target)
			cleanupErr := api.Cleanup(t.Context(), lifecycle.UndoOptions{})

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, tt.wantMsg)
			}
			require.NoError(t, cleanupErr)
		})
	}
}

func TestExistingVariable(t *testing.T) {
	tests := []struct {
		name string
		v    *gl.ProjectVariable
		want lifecycle.ExistingVariable
	}{
		{name: "plain", v: &gl.ProjectVariable{Value: "prod", Protected: true, VariableType: gl.EnvVariableType}, want: lifecycle.ExistingVariable{Value: "prod", Protected: true}},
		{name: "masked", v: &gl.ProjectVariable{Masked: true}, want: lifecycle.ExistingVariable{NotPlain: "masked"}},
		{name: "masked and hidden", v: &gl.ProjectVariable{Masked: true, Hidden: true}, want: lifecycle.ExistingVariable{NotPlain: "hidden"}},
		{name: "a file", v: &gl.ProjectVariable{VariableType: gl.FileVariableType}, want: lifecycle.ExistingVariable{NotPlain: "a file variable"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := existingVariable(tt.v)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEngineProjectHasVariablesRequiresTheProject(t *testing.T) {
	// Arrange
	api, _ := newEngine(t)
	api.state.project = nil

	// Act
	_, err := api.ProjectHasVariables(t.Context(), []service.Variable{{Name: "TARGET"}})

	// Assert
	require.ErrorIs(t, err, errNoProject)
}
