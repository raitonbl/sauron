package builtin

import (
	"context"
	"io"
	"strings"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

type MockBasedArchiver struct {
	mock.Mock
}

func (m *MockBasedArchiver) ShouldContain(ctx context.Context, path string, entries []service.EntryRow) error {
	return m.Called(ctx, path, entries).Error(0)
}

func (m *MockBasedArchiver) ShouldContainExactly(ctx context.Context, path string, entries []service.EntryRow) error {
	return m.Called(ctx, path, entries).Error(0)
}

func (m *MockBasedArchiver) ShouldNotContain(ctx context.Context, path string, entries []service.EntryRow) error {
	return m.Called(ctx, path, entries).Error(0)
}

func (m *MockBasedArchiver) ShouldContainEntry(ctx context.Context, path, entry string) error {
	return m.Called(ctx, path, entry).Error(0)
}

func (m *MockBasedArchiver) ShouldNotContainEntry(ctx context.Context, path, entry string) error {
	return m.Called(ctx, path, entry).Error(0)
}

// Calls use with the content its Return gives, unless that Return gives an error.
func (m *MockBasedArchiver) Read(ctx context.Context, path, entry string, use func(io.Reader) error) error {
	args := m.Called(ctx, path, entry, use)
	if err := args.Error(1); err != nil {
		return err
	}
	return use(strings.NewReader(args.String(0)))
}

func (m *MockBasedArchiver) Extract(ctx context.Context, path, entry string, w io.Writer) error {
	return m.Called(ctx, path, entry, w).Error(0)
}
