package plugin

import (
	"github.com/cucumber/godog"
	"github.com/stretchr/testify/mock"
)

// MockBasedRegistry is the testify mock of Registry.
type MockBasedRegistry struct {
	mock.Mock
}

func (m *MockBasedRegistry) BindTo(sc *godog.ScenarioContext) {
	m.Called(sc)
}
