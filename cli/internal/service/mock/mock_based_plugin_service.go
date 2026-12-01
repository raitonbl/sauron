package mock

import (
	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type MockBasedPluginService struct {
	mock.Mock
}

func (m *MockBasedPluginService) List() []service.Plugin {
	args := m.Called()
	out, _ := args.Get(0).([]service.Plugin)
	return out
}
