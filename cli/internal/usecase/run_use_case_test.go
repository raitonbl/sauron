package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

func TestRunUseCaseExecute(t *testing.T) {
	monitor := &servicemock.MockBasedMonitor{}
	drain := make(chan struct{})
	plan := service.ExecutionPlan{ID: "01JDZ8AAAAAAAAAAAAAAAAAAAA", Name: "Release check", Path: "collections/smoke", ReportDir: "out", Monitor: monitor, Drain: drain}
	result := &service.ExecutionResult{Results: []service.ScenarioResult{{Scenario: service.Scenario{Source: service.Source{Path: "collections/smoke/a.feature", Collection: "smoke"}}, Outcome: service.OutcomePassed}}}
	npm := []plugin.Descriptor{{Alias: "npm", Name: "npm", Description: "npm registry", Version: "0.3.1", Settings: []plugin.Setting{{Key: "url", Value: "https://npm.local"}}}}
	npmConfig := config.Configuration{Plugins: map[string]config.Plugin{"npm": {File: "npm.plugin"}}}
	tests := []struct {
		name        string
		descriptors []plugin.Descriptor
		cfg         config.Configuration
		result      *service.ExecutionResult
		err         error
		wantPlugins []service.ReportedPlugin
		want        *RunResult
		wantErr     error
	}{
		{name: "hands the request to the execution service", result: result, want: result},
		{name: "returns the execution service's error", err: errBoom, wantErr: errBoom},
		{name: "returns what ran with the execution service's error", result: result, err: errBoom, want: result, wantErr: errBoom},
		{
			name: "the plan carries the plugins", descriptors: npm, cfg: npmConfig, result: result, want: result,
			wantPlugins: []service.ReportedPlugin{{Alias: "npm", Name: "npm", Version: "0.3.1", File: "npm.plugin"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			want := plan
			want.Plugins = tt.wantPlugins
			executions := &servicemock.MockBasedExecutionService{}
			executions.On("Run", mock.Anything, want).Return(tt.result, tt.err).Once()
			descriptors := func() []plugin.Descriptor { return tt.descriptors }

			// Act
			got, err := NewRunUseCase(executions, descriptors, tt.cfg).Execute(t.Context(), RunRequest{ID: plan.ID, Name: plan.Name, Path: plan.Path, ReportDir: plan.ReportDir, Monitor: monitor, Drain: drain})

			// Assert
			executions.AssertExpectations(t)
			assert.Same(t, tt.want, got)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}
