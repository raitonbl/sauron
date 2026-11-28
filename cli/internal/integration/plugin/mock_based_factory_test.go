package plugin

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/plugin-sdk/extension"
)

type MockBasedFactory struct {
	mock.Mock
}

func (m *MockBasedFactory) Capabilities() []extension.Capability {
	capabilities, _ := m.Called().Get(0).([]extension.Capability)
	return capabilities
}

func (m *MockBasedFactory) Metadata() extension.Metadata {
	metadata, _ := m.Called().Get(0).(extension.Metadata)
	return metadata
}

func (m *MockBasedFactory) Schema() extension.Schema {
	schema, _ := m.Called().Get(0).(extension.Schema)
	return schema
}

func (m *MockBasedFactory) New(ctx context.Context, cfg extension.Configuration) (extension.Extension, error) {
	args := m.Called(ctx, cfg)
	ext, _ := args.Get(0).(extension.Extension)
	return ext, args.Error(1)
}
