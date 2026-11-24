package service

import (
	"io"

	"github.com/stretchr/testify/mock"
)

type MockBasedLogs struct {
	mock.Mock
}

// Open returns what the expectation set with On("Open", scenario).Return(log, err).
func (m *MockBasedLogs) Open(scenario Scenario) (io.WriteCloser, error) {
	args := m.Called(scenario)
	log, _ := args.Get(0).(io.WriteCloser)
	return log, args.Error(1)
}
