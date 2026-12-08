package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func TestPutVariables(t *testing.T) {
	target := service.Variable{Name: "TARGET", Value: "staging"}
	dryRun := service.Variable{Name: "DRY_RUN", Value: "true"}
	plain := ExistingVariable{Value: "prod", Protected: true}
	tests := []struct {
		name      string
		variables []service.Variable
		setup     func(h *MockBasedVariableHost)
		wantErr   error
		wantMsg   string
	}{
		{
			name:      "a variable the project lacks is created",
			variables: []service.Variable{target},
			setup: func(h *MockBasedVariableHost) {
				h.On("Variables", mock.Anything).Return(map[string]ExistingVariable{}, nil).Once()
				h.On("CreateVariable", mock.Anything, target).Return(nil).Once()
			},
		},
		{
			name:      "a plain variable the project has is updated, with what it was",
			variables: []service.Variable{target, dryRun},
			setup: func(h *MockBasedVariableHost) {
				h.On("Variables", mock.Anything).Return(map[string]ExistingVariable{"TARGET": plain}, nil).Once()
				h.On("UpdateVariable", mock.Anything, target, plain).Return(nil).Once()
				h.On("CreateVariable", mock.Anything, dryRun).Return(nil).Once()
			},
		},
		{
			name:      "a variable that is not plain changes nothing, even the rows before it",
			variables: []service.Variable{dryRun, target},
			setup: func(h *MockBasedVariableHost) {
				h.On("Variables", mock.Anything).Return(map[string]ExistingVariable{"TARGET": {NotPlain: "masked"}}, nil).Once()
			},
			wantErr: ErrVariableNotPlain,
			wantMsg: `acme: project variable "TARGET" is masked`,
		},
		{
			name:      "a name given twice reads nothing",
			variables: []service.Variable{target, {Name: "TARGET", Value: "prod"}},
			wantErr:   ErrVariableRepeated,
			wantMsg:   `acme: project variable "TARGET"`,
		},
		{
			name:      "the host cannot list the variables",
			variables: []service.Variable{target},
			setup: func(h *MockBasedVariableHost) {
				h.On("Variables", mock.Anything).Return(nil, errBoom).Once()
			},
			wantErr: errBoom,
		},
		{
			name:      "a write that fails stops the rows after it",
			variables: []service.Variable{target, dryRun},
			setup: func(h *MockBasedVariableHost) {
				h.On("Variables", mock.Anything).Return(map[string]ExistingVariable{}, nil).Once()
				h.On("CreateVariable", mock.Anything, target).Return(errBoom).Once()
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			host := &MockBasedVariableHost{}
			host.Test(t)
			t.Cleanup(func() { host.AssertExpectations(t) })
			host.On("RequireProject").Return(nil).Once()
			if tt.setup != nil {
				tt.setup(host)
			}

			// Act
			err := PutVariables(t.Context(), "acme", host, tt.variables)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, tt.wantMsg)
			}
		})
	}
}

func TestPutVariablesRequiresTheProject(t *testing.T) {
	// Arrange
	host := &MockBasedVariableHost{}
	host.Test(t)
	t.Cleanup(func() { host.AssertExpectations(t) })
	host.On("RequireProject").Return(errNoProject).Once()

	// Act
	err := PutVariables(t.Context(), "acme", host, []service.Variable{{Name: "TARGET"}})

	// Assert
	require.ErrorIs(t, err, errNoProject)
}
