package runner

import "github.com/stretchr/testify/mock"

type MockBasedTraceFileRouter struct {
	mock.Mock
}

func (m *MockBasedTraceFileRouter) Open(traceID, dir string) error {
	return m.Called(traceID, dir).Error(0)
}

func (m *MockBasedTraceFileRouter) Close(traceID string) error {
	return m.Called(traceID).Error(0)
}
