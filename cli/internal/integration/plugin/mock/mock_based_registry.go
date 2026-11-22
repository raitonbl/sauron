package mock

import (
	"github.com/cucumber/godog"
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
)

// MockBasedRegistry is the testify mock of plugin.Registry.
type MockBasedRegistry struct {
	mock.Mock
}

func (m *MockBasedRegistry) BindTo(sc *godog.ScenarioContext, b *runtime.Binder, shared plugin.Shared) {
	m.Called(sc, b, shared)
}

func (m *MockBasedRegistry) Check(text string) error {
	return m.Called(text).Error(0)
}

func (m *MockBasedRegistry) Sentences() []plugin.Sentence {
	sentences, _ := m.Called().Get(0).([]plugin.Sentence)
	return sentences
}
