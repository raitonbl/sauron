package execution

import "github.com/stretchr/testify/mock"

type MockBasedTelemetryFiles struct {
	mock.Mock
}

func (m *MockBasedTelemetryFiles) Open(traceID, dir string) error {
	return m.Called(traceID, dir).Error(0)
}

func (m *MockBasedTelemetryFiles) Close(traceID string) error {
	return m.Called(traceID).Error(0)
}
