package orchestrator

import (
	"github.com/stretchr/testify/mock"
)

// MockBasedDiscovery is the testify mock of Discovery.
type MockBasedDiscovery struct {
	mock.Mock
}

// Discover returns what the expectation set with On("Discover", paths).Return(units, err).
func (m *MockBasedDiscovery) Discover(paths []string) ([]Unit, error) {
	args := m.Called(paths)
	units, _ := args.Get(0).([]Unit)
	return units, args.Error(1)
}
