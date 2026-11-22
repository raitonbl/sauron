package mock

import (
	"github.com/cucumber/godog"
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/cli/internal/integration/binding"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
)

// MockBasedRegistry is the testify mock of plugin.Registry.
type MockBasedRegistry struct {
	mock.Mock
}

func (m *MockBasedRegistry) BindTo(sc *godog.ScenarioContext, b *binding.Binder, shared plugin.Shared) {
	m.Called(sc, b, shared)
}
