package plugin

import (
	"github.com/cucumber/godog"
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/cli/pkg/kit/notation"
)

// MockBasedRegistry is the testify mock of Registry.
type MockBasedRegistry struct {
	mock.Mock
}

func (m *MockBasedRegistry) BindTo(sc *godog.ScenarioContext, b *notation.Binder, shared Shared) {
	m.Called(sc, b, shared)
}
