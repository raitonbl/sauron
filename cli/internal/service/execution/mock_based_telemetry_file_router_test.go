package execution

import "github.com/stretchr/testify/mock"

type MockBasedTelemetryFileRouter struct {
	mock.Mock
}

func (m *MockBasedTelemetryFileRouter) Open(traceID, dir string) error {
	return m.Called(traceID, dir).Error(0)
}

func (m *MockBasedTelemetryFileRouter) Close(traceID string) error {
	return m.Called(traceID).Error(0)
}
