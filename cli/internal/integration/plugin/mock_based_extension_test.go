package plugin

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/plugin-sdk/extension"
)

// MockBasedExtension is the testify mock of Extension.
type MockBasedExtension struct {
	mock.Mock
}

func (m *MockBasedExtension) Close() error {
	return m.Called().Error(0)
}

func (m *MockBasedExtension) Capabilities(ctx context.Context) ([]extension.Capability, error) {
	args := m.Called(ctx)
	exprs, _ := args.Get(0).([]extension.Capability)
	return exprs, args.Error(1)
}

func (m *MockBasedExtension) Configure(ctx context.Context, cfg extension.Configuration) error {
	return m.Called(ctx, cfg).Error(0)
}

func (m *MockBasedExtension) Execute(ctx context.Context, req extension.Request) (extension.Response, error) {
	args := m.Called(ctx, req)
	resp, _ := args.Get(0).(extension.Response)
	return resp, args.Error(1)
}
