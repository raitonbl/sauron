package runs

import "github.com/stretchr/testify/mock"

// MockBasedRecorder is a testify mock of a Recorder with string IDs: the Recorder of
// an engine that Git events never start.
type MockBasedRecorder struct {
	mock.Mock
}

func (m *MockBasedRecorder) Require() error {
	return m.Called().Error(0)
}

func (m *MockBasedRecorder) Record(id string) {
	m.Called(id)
}
