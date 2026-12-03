package runner

import "github.com/stretchr/testify/mock"

// OnProgress is recorded, not expected: progress keeps the report of each trace in it.
type MockBasedTraceFileRouter struct {
	mock.Mock
	progress map[string]func(message string, attempt int)
}

func (m *MockBasedTraceFileRouter) OnProgress(traceID string, report func(message string, attempt int)) {
	if m.progress == nil {
		m.progress = map[string]func(string, int){}
	}
	m.progress[traceID] = report
}

func (m *MockBasedTraceFileRouter) Open(traceID, dir string) error {
	return m.Called(traceID, dir).Error(0)
}

func (m *MockBasedTraceFileRouter) Close(traceID string) error {
	return m.Called(traceID).Error(0)
}
