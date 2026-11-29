package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/event"
	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

func TestRunUseCaseExecute(t *testing.T) {
	drain := make(chan struct{})
	bus := event.New[service.Event]()
	plan := service.ExecutionPlan{ID: "01JDZ8AAAAAAAAAAAAAAAAAAAA", Name: "Release check", Path: "collections/smoke", ReportDir: "out", Events: bus, Drain: drain}
	result := &service.ExecutionResult{Results: []service.ScenarioResult{{Scenario: service.Scenario{Source: service.Source{Path: "collections/smoke/a.feature", Collection: "smoke"}}, Outcome: service.OutcomePassed}}}
	npm := []service.Plugin{{Alias: "npm", Name: "npm", Description: "npm registry", Version: "0.3.1", File: "npm.plugin", Settings: []service.PluginSetting{{Key: "url", Value: "https://npm.local"}}}}
	tests := []struct {
		name    string
		plugins []service.Plugin
		result  *service.ExecutionResult
		err     error
		want    *RunResult
		wantErr error
	}{
		{name: "hands the request to the execution service", result: result, want: result},
		{name: "returns the execution service's error", err: errBoom, wantErr: errBoom},
		{name: "returns what ran with the execution service's error", result: result, err: errBoom, want: result, wantErr: errBoom},
		{name: "the plan carries the plugins", plugins: npm, result: result, want: result},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			want := plan
			want.Plugins = tt.plugins
			executions := &servicemock.MockBasedRunner{}
			executions.On("Run", mock.Anything, want).Return(tt.result, tt.err).Once()
			plugins := &servicemock.MockBasedPluginService{}
			plugins.On("List").Return(tt.plugins).Once()

			// Act
			got, err := NewRunUseCase(executions, plugins).Execute(t.Context(), RunRequest{ID: plan.ID, Name: plan.Name, Path: plan.Path, ReportDir: plan.ReportDir, Events: bus, Drain: drain})

			// Assert
			executions.AssertExpectations(t)
			plugins.AssertExpectations(t)
			assert.Same(t, tt.want, got)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}
