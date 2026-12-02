package mock

import (
	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

type MockBasedPluginService struct {
	mock.Mock
}

func (m *MockBasedPluginService) List() []model.Plugin {
	args := m.Called()
	out, _ := args.Get(0).([]model.Plugin)
	return out
}
