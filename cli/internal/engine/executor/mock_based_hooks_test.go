package executor

import (
	"context"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/cli/internal/engine/language"
)

// MockBasedHooks is the testify mock of Hooks: each method is one hook, which
// hands back the context it was given and the error the expectation set with
// On("<Hook>", ...).Return(err).
type MockBasedHooks struct {
	mock.Mock
}

// Hooks returns Hooks that call the mock's methods.
func (m *MockBasedHooks) Hooks() Hooks {
	return Hooks{
		BeforeScenario: []BeforeScenarioHook{m.BeforeScenario},
		AfterScenario:  []AfterScenarioHook{m.AfterScenario},
		BeforeStep:     []BeforeStepHook{m.BeforeStep},
		AfterStep:      []AfterStepHook{m.AfterStep},
	}
}

func (m *MockBasedHooks) BeforeScenario(ctx context.Context, scenario language.Scenario) (context.Context, error) {
	return ctx, m.Called(ctx, scenario).Error(0)
}

func (m *MockBasedHooks) AfterScenario(ctx context.Context, scenario language.Scenario, err error) (context.Context, error) {
	return ctx, m.Called(ctx, scenario, err).Error(0)
}

func (m *MockBasedHooks) BeforeStep(ctx context.Context, step *messages.PickleStep) (context.Context, error) {
	return ctx, m.Called(ctx, step).Error(0)
}

func (m *MockBasedHooks) AfterStep(ctx context.Context, step *messages.PickleStep, err error) (context.Context, error) {
	return ctx, m.Called(ctx, step, err).Error(0)
}
