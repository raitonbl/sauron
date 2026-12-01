package extension

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockBasedFactory is a testify mock of a Factory.
type MockBasedFactory struct {
	mock.Mock
}

func (m *MockBasedFactory) Capabilities() []Capability {
	capabilities, _ := m.Called().Get(0).([]Capability)
	return capabilities
}

func (m *MockBasedFactory) Metadata() Metadata {
	metadata, _ := m.Called().Get(0).(Metadata)
	return metadata
}

func (m *MockBasedFactory) Schema() Schema {
	schema, _ := m.Called().Get(0).(Schema)
	return schema
}

func (m *MockBasedFactory) New(ctx context.Context, cfg Configuration) (Extension, error) {
	args := m.Called(ctx, cfg)
	ext, _ := args.Get(0).(Extension)
	return ext, args.Error(1)
}
