package mock

import (
	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/app/config"

	"github.com/raitonbl/sauron/cli/internal/execution/integration"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
)

type MockBasedSentenceCatalog struct {
	mock.Mock
}

func (m *MockBasedSentenceCatalog) Definitions() []integration.SentenceDefinition {
	definitions, _ := m.Called().Get(0).([]integration.SentenceDefinition)
	return definitions
}

func (m *MockBasedSentenceCatalog) Check(text string) error {
	return m.Called(text).Error(0)
}

func (m *MockBasedSentenceCatalog) Bind(sc integration.StepRegistry, b *runtime.Binder, s integration.ScenarioScope) error {
	return m.Called(sc, b, s).Error(0)
}

func (m *MockBasedSentenceCatalog) UndefinedTypes(types map[string]config.Type) []integration.UndefinedType {
	undefined, _ := m.Called(types).Get(0).([]integration.UndefinedType)
	return undefined
}
