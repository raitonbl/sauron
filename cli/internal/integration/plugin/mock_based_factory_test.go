package plugin

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/plugin-sdk/extension"
)

// MockBasedFactory is the testify mock of plugin-sdk's extension.Factory.
type MockBasedFactory struct {
	mock.Mock
}

func (m *MockBasedFactory) Capabilities() []extension.Capability {
	capabilities, _ := m.Called().Get(0).([]extension.Capability)
	return capabilities
}

func (m *MockBasedFactory) New(ctx context.Context, cfg extension.Configuration) (extension.Extension, error) {
	args := m.Called(ctx, cfg)
	ext, _ := args.Get(0).(extension.Extension)
	return ext, args.Error(1)
}
