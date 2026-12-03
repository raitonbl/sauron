package mock

import (
	"context"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// Initialize registers one hook of each kind: each calls the mock's method of that name with the scenario's
// or the step's name, and returns the context it was given with the expectation's error.
type MockBasedScenarioInitializer struct {
	mock.Mock
}

func (m *MockBasedScenarioInitializer) Initialize(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
	sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
		return ctx, m.BeforeScenario(ctx, p.Name)
	})
	sc.StepContext().Before(func(ctx context.Context, st *godog.Step) (context.Context, error) {
		return ctx, m.BeforeStep(ctx, st.Text)
	})
	sc.StepContext().After(func(ctx context.Context, st *godog.Step, _ godog.StepResultStatus, err error) (context.Context, error) {
		return ctx, m.AfterStep(ctx, st.Text, err)
	})
	sc.After(func(ctx context.Context, p *godog.Scenario, err error) (context.Context, error) {
		return ctx, m.AfterScenario(ctx, p.Name, err)
	})
}

func (m *MockBasedScenarioInitializer) BeforeScenario(ctx context.Context, scenario string) error {
	return m.Called(ctx, scenario).Error(0)
}

func (m *MockBasedScenarioInitializer) AfterScenario(ctx context.Context, scenario string, err error) error {
	return m.Called(ctx, scenario, err).Error(0)
}

func (m *MockBasedScenarioInitializer) BeforeStep(ctx context.Context, step string) error {
	return m.Called(ctx, step).Error(0)
}

func (m *MockBasedScenarioInitializer) AfterStep(ctx context.Context, step string, err error) error {
	return m.Called(ctx, step, err).Error(0)
}
