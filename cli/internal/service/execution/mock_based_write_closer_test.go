package execution

import "github.com/stretchr/testify/mock"

type MockBasedWriteCloser struct {
	mock.Mock
}

// Write returns what the expectation set with On("Write", p).Return(n, err).
func (m *MockBasedWriteCloser) Write(p []byte) (int, error) {
	args := m.Called(p)
	return args.Int(0), args.Error(1)
}

// Close returns what the expectation set with On("Close").Return(err).
func (m *MockBasedWriteCloser) Close() error {
	return m.Called().Error(0)
}
