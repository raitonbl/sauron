package plugin

import (
	"github.com/stretchr/testify/mock"
)

// MockBasedExtensionFactory is the testify mock of ExtensionFactory.
type MockBasedExtensionFactory struct {
	mock.Mock
}

func (m *MockBasedExtensionFactory) Launch() (Extension, error) {
	args := m.Called()
	ext, _ := args.Get(0).(Extension)
	return ext, args.Error(1)
}
