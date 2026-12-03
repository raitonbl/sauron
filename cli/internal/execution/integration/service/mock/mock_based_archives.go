package mock

import (
	"context"
	"regexp"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

type MockBasedArchives struct {
	mock.Mock
}

func (m *MockBasedArchives) ArchiveShouldContainEntry(ctx context.Context, archive, entry string) error {
	return m.Called(ctx, archive, entry).Error(0)
}

func (m *MockBasedArchives) ArchiveShouldNotContainEntry(ctx context.Context, archive, entry string) error {
	return m.Called(ctx, archive, entry).Error(0)
}

func (m *MockBasedArchives) ArchiveShouldContain(ctx context.Context, archive string, entries []service.EntryRow) error {
	return m.Called(ctx, archive, entries).Error(0)
}

func (m *MockBasedArchives) ArchiveShouldContainExactly(ctx context.Context, archive string, entries []service.EntryRow) error {
	return m.Called(ctx, archive, entries).Error(0)
}

func (m *MockBasedArchives) ArchiveShouldNotContain(ctx context.Context, archive string, entries []service.EntryRow) error {
	return m.Called(ctx, archive, entries).Error(0)
}

func (m *MockBasedArchives) ArchiveEntryShouldContain(ctx context.Context, archive, entry, text string) error {
	return m.Called(ctx, archive, entry, text).Error(0)
}

func (m *MockBasedArchives) ArchiveEntryShouldNotContain(ctx context.Context, archive, entry, text string) error {
	return m.Called(ctx, archive, entry, text).Error(0)
}

func (m *MockBasedArchives) ArchiveEntryShouldMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error {
	return m.Called(ctx, archive, entry, re).Error(0)
}

func (m *MockBasedArchives) ArchiveEntryShouldNotMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error {
	return m.Called(ctx, archive, entry, re).Error(0)
}

func (m *MockBasedArchives) ArchiveEntryIsSaved(ctx context.Context, archive, entry, key string) (context.Context, error) {
	args := m.Called(ctx, archive, entry, key)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedArchives) ArchiveEntryIsExtracted(ctx context.Context, archive, entry, alias string) (context.Context, error) {
	args := m.Called(ctx, archive, entry, alias)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedArchives) DownloadedArchiveShouldContain(ctx context.Context, url, alias string, entries []service.EntryRow) error {
	return m.Called(ctx, url, alias, entries).Error(0)
}

func (m *MockBasedArchives) DownloadedArchiveShouldContainExactly(ctx context.Context, url, alias string, entries []service.EntryRow) error {
	return m.Called(ctx, url, alias, entries).Error(0)
}
