package lifecycle

import "github.com/stretchr/testify/mock"

type MockBasedRunRecorder struct {
	mock.Mock
}

func (m *MockBasedRunRecorder) Require() error {
	return m.Called().Error(0)
}

func (m *MockBasedRunRecorder) Record(id string) {
	m.Called(id)
}
