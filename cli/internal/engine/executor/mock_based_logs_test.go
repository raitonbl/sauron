package executor

import (
	"io"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/engine/language"
)

// MockBasedLogs is the testify mock of Logs.
type MockBasedLogs struct {
	mock.Mock
}

// Open returns what the expectation set with On("Open", scenario).Return(log, err).
func (m *MockBasedLogs) Open(scenario language.Scenario) (io.WriteCloser, error) {
	args := m.Called(scenario)
	log, _ := args.Get(0).(io.WriteCloser)
	return log, args.Error(1)
}
