package plugin

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/plugin-sdk/extension"
)

type MockBasedPluginExtension struct {
	mock.Mock
}

func (m *MockBasedPluginExtension) Close() error {
	return m.Called().Error(0)
}

func (m *MockBasedPluginExtension) Capabilities(ctx context.Context) (pluginCapabilities, error) {
	args := m.Called(ctx)
	capabilities, _ := args.Get(0).(pluginCapabilities)
	return capabilities, args.Error(1)
}

func (m *MockBasedPluginExtension) Configure(ctx context.Context, cfg extension.Configuration) error {
	return m.Called(ctx, cfg).Error(0)
}

func (m *MockBasedPluginExtension) Execute(ctx context.Context, req extension.Request) (extension.Response, error) {
	args := m.Called(ctx, req)
	resp, _ := args.Get(0).(extension.Response)
	return resp, args.Error(1)
}
