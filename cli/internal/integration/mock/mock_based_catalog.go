package mock

import (
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/cli/internal/integration"
	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
)

// MockBasedCatalog is the testify mock of integration.Catalog.
type MockBasedCatalog struct {
	mock.Mock
}

func (m *MockBasedCatalog) Definitions() []integration.Definition {
	definitions, _ := m.Called().Get(0).([]integration.Definition)
	return definitions
}

func (m *MockBasedCatalog) Check(text string) error {
	return m.Called(text).Error(0)
}

func (m *MockBasedCatalog) Bind(sc integration.StepRegistry, b *runtime.Binder, s integration.Scope) error {
	return m.Called(sc, b, s).Error(0)
}
