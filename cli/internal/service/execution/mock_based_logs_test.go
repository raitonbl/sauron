package execution

import (
	"io"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/service"
)

type MockBasedLogs struct {
	mock.Mock
}

// Open returns what the expectation set with On("Open", scenario).Return(log, err).
func (m *MockBasedLogs) Open(scenario service.Scenario) (io.WriteCloser, error) {
	args := m.Called(scenario)
	log, _ := args.Get(0).(io.WriteCloser)
	return log, args.Error(1)
}
