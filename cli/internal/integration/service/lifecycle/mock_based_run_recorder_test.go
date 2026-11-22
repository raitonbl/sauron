package lifecycle

import "github.com/stretchr/testify/mock"

// MockBasedRunRecorder is a testify mock of a RunRecorder with string IDs: the RunRecorder of
// an engine that Git events never start.
type MockBasedRunRecorder struct {
	mock.Mock
}

func (m *MockBasedRunRecorder) Require() error {
	return m.Called().Error(0)
}

func (m *MockBasedRunRecorder) Record(id string) {
	m.Called(id)
}
