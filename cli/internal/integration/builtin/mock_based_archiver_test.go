package builtin

import (
	"context"
	"io"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedArchiver is the testify mock of archiver.
type MockBasedArchiver struct {
	mock.Mock
}

func (m *MockBasedArchiver) ShouldContain(ctx context.Context, path string, entries []service.Entry) error {
	return m.Called(ctx, path, entries).Error(0)
}

func (m *MockBasedArchiver) ShouldContainExactly(ctx context.Context, path string, entries []service.Entry) error {
	return m.Called(ctx, path, entries).Error(0)
}

func (m *MockBasedArchiver) ShouldNotContain(ctx context.Context, path string, entries []service.Entry) error {
	return m.Called(ctx, path, entries).Error(0)
}

func (m *MockBasedArchiver) ShouldContainEntry(ctx context.Context, path, entry string) error {
	return m.Called(ctx, path, entry).Error(0)
}

func (m *MockBasedArchiver) ShouldNotContainEntry(ctx context.Context, path, entry string) error {
	return m.Called(ctx, path, entry).Error(0)
}

func (m *MockBasedArchiver) Read(ctx context.Context, path, entry string) ([]byte, error) {
	args := m.Called(ctx, path, entry)
	b, _ := args.Get(0).([]byte)
	return b, args.Error(1)
}

func (m *MockBasedArchiver) Extract(ctx context.Context, path, entry string, w io.Writer) error {
	return m.Called(ctx, path, entry, w).Error(0)
}
