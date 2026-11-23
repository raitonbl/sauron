package mock

import (
	"context"
	"regexp"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedArchive is the testify mock of service.Archive.
type MockBasedArchive struct {
	mock.Mock
}

func (m *MockBasedArchive) ArchiveShouldContainEntry(ctx context.Context, archive, entry string) error {
	return m.Called(ctx, archive, entry).Error(0)
}

func (m *MockBasedArchive) ArchiveShouldNotContainEntry(ctx context.Context, archive, entry string) error {
	return m.Called(ctx, archive, entry).Error(0)
}

func (m *MockBasedArchive) ArchiveShouldContain(ctx context.Context, archive string, entries []service.Entry) error {
	return m.Called(ctx, archive, entries).Error(0)
}

func (m *MockBasedArchive) ArchiveShouldContainExactly(ctx context.Context, archive string, entries []service.Entry) error {
	return m.Called(ctx, archive, entries).Error(0)
}

func (m *MockBasedArchive) ArchiveShouldNotContain(ctx context.Context, archive string, entries []service.Entry) error {
	return m.Called(ctx, archive, entries).Error(0)
}

func (m *MockBasedArchive) ArchiveEntryShouldContain(ctx context.Context, archive, entry, text string) error {
	return m.Called(ctx, archive, entry, text).Error(0)
}

func (m *MockBasedArchive) ArchiveEntryShouldNotContain(ctx context.Context, archive, entry, text string) error {
	return m.Called(ctx, archive, entry, text).Error(0)
}

func (m *MockBasedArchive) ArchiveEntryShouldMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error {
	return m.Called(ctx, archive, entry, re).Error(0)
}

func (m *MockBasedArchive) ArchiveEntryShouldNotMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error {
	return m.Called(ctx, archive, entry, re).Error(0)
}

func (m *MockBasedArchive) ArchiveEntryIsSaved(ctx context.Context, archive, entry, key string) (context.Context, error) {
	args := m.Called(ctx, archive, entry, key)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedArchive) ArchiveEntryIsExtracted(ctx context.Context, archive, entry, alias string) (context.Context, error) {
	args := m.Called(ctx, archive, entry, alias)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedArchive) DownloadedArchiveShouldContain(ctx context.Context, url, alias string, entries []service.Entry) error {
	return m.Called(ctx, url, alias, entries).Error(0)
}

func (m *MockBasedArchive) DownloadedArchiveShouldContainExactly(ctx context.Context, url, alias string, entries []service.Entry) error {
	return m.Called(ctx, url, alias, entries).Error(0)
}
