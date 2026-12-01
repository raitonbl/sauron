package cmd

import (
	"github.com/stretchr/testify/mock"
	"go.uber.org/fx/fxevent"
)

type MockBasedLogger struct {
	mock.Mock
}

func (m *MockBasedLogger) LogEvent(e fxevent.Event) {
	m.Called(e)
}
