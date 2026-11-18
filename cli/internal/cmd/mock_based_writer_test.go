package cmd

import "github.com/stretchr/testify/mock"

// MockBasedWriter is the testify mock of io.Writer, the commands' output.
type MockBasedWriter struct {
	mock.Mock
}

// Write returns what the expectation set with On("Write", p).Return(n, err).
func (m *MockBasedWriter) Write(p []byte) (int, error) {
	args := m.Called(p)
	return args.Int(0), args.Error(1)
}
