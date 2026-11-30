package components

import "github.com/stretchr/testify/mock"

// An expectation returns the count and the error, or a func that writes p.
type MockBasedWriter struct {
	mock.Mock
}

func (m *MockBasedWriter) Write(p []byte) (int, error) {
	args := m.Called(p)
	if write, ok := args.Get(0).(func([]byte) (int, error)); ok {
		return write(p)
	}
	return args.Int(0), args.Error(1)
}
