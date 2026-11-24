package mock

import (
	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/service"
)

type MockBasedMonitor struct {
	mock.Mock
}

func (m *MockBasedMonitor) Notify(e service.Event) {
	m.Called(e)
}
