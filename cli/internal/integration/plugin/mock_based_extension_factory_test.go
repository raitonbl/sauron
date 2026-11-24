package plugin

import (
	"github.com/stretchr/testify/mock"
)

type MockBasedExtensionFactory struct {
	mock.Mock
}

func (m *MockBasedExtensionFactory) Launch() (pluginExtension, error) {
	args := m.Called()
	ext, _ := args.Get(0).(pluginExtension)
	return ext, args.Error(1)
}
