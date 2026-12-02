package builtin

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"unicode/utf8"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

func (t *toolkit) ArchiveShouldContainEntry(ctx context.Context, archive, entry string) error {
	return t.onFile(archive, func(p string) error { return t.archiver.ShouldContainEntry(ctx, p, entry) })
}

func (t *toolkit) ArchiveShouldNotContainEntry(ctx context.Context, archive, entry string) error {
	return t.onFile(archive, func(p string) error { return t.archiver.ShouldNotContainEntry(ctx, p, entry) })
}

func (t *toolkit) ArchiveShouldContain(ctx context.Context, archive string, entries []service.EntryRow) error {
	return t.onFile(archive, func(p string) error { return t.archiver.ShouldContain(ctx, p, entries) })
}

func (t *toolkit) ArchiveShouldContainExactly(ctx context.Context, archive string, entries []service.EntryRow) error {
	return t.onFile(archive, func(p string) error { return t.archiver.ShouldContainExactly(ctx, p, entries) })
}

func (t *toolkit) ArchiveShouldNotContain(ctx context.Context, archive string, entries []service.EntryRow) error {
	return t.onFile(archive, func(p string) error { return t.archiver.ShouldNotContain(ctx, p, entries) })
}

func (t *toolkit) onArchiveEntryText(ctx context.Context, archive, entry string, check textCheck) error {
	return t.onFile(archive, func(p string) error {
		var failure *step.MismatchError
		if err := t.archiver.Read(ctx, p, entry, func(content io.Reader) (err error) {
			failure, err = check(content)
			return err
		}); err != nil {
			return err
		}
		return t.notMet("archive "+archive+" entry "+entry, failure)
	})
}

func (t *toolkit) ArchiveEntryShouldContain(ctx context.Context, archive, entry, text string) error {
	return t.onArchiveEntryText(ctx, archive, entry, t.contains(text))
}

func (t *toolkit) ArchiveEntryShouldNotContain(ctx context.Context, archive, entry, text string) error {
	return t.onArchiveEntryText(ctx, archive, entry, t.notContains(text))
}

func (t *toolkit) ArchiveEntryShouldMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error {
	return t.onArchiveEntryText(ctx, archive, entry, t.matches(re))
}

func (t *toolkit) ArchiveEntryShouldNotMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error {
	return t.onArchiveEntryText(ctx, archive, entry, t.notMatches(re))
}

func (t *toolkit) ArchiveEntryIsSaved(ctx context.Context, archive, entry, key string) (context.Context, error) {
	return ctx, t.onFile(archive, func(p string) error {
		var content []byte
		if err := t.archiver.Read(ctx, p, entry, func(r io.Reader) (err error) {
			content, err = t.readAtMost(r, t.maxSavedEntrySize)
			return err
		}); err != nil {
			return err
		}
		if t.maxSavedEntrySize > 0 && int64(len(content)) > t.maxSavedEntrySize {
			return fmt.Errorf("builtin: archive %s entry %s: more than archive.max_saved_entry_size (%d bytes)", archive, entry, t.maxSavedEntrySize)
		}
		if !utf8.Valid(content) {
			return fmt.Errorf("builtin: archive %s entry %s: not UTF-8 text", archive, entry)
		}
		return t.values.Set(key, string(content))
	})
}

// Reads limit+1 bytes when limit is positive, so an overrun shows without reading past it.
func (t *toolkit) readAtMost(r io.Reader, limit int64) ([]byte, error) {
	if limit > 0 {
		r = io.LimitReader(r, limit+1)
	}
	return io.ReadAll(r) //nolint:wrapcheck // the archive names the entry
}

// Goes through the workspace, so the entry of one archive file is extracted once;
// archive.max_extracted_size bounds it, not the download limit.
func (t *toolkit) ArchiveEntryIsExtracted(ctx context.Context, archive, entry, alias string) (context.Context, error) {
	return ctx, t.onFile(archive, func(p string) error {
		_, err := t.ws.Extract(ctx, workspace.Source{Key: "archive:" + p + "!" + entry, Name: entry}, alias, func(ctx context.Context, w io.Writer) error {
			return t.archiver.Extract(ctx, p, entry, w)
		})
		return err
	})
}

func (t *toolkit) DownloadedArchiveShouldContain(ctx context.Context, rawURL, alias string, entries []service.EntryRow) error {
	p, err := t.download(ctx, t.ws.Fetch, rawURL, alias, nil)
	if err != nil {
		return err
	}
	return t.archiver.ShouldContain(ctx, p, entries)
}

func (t *toolkit) DownloadedArchiveShouldContainExactly(ctx context.Context, rawURL, alias string, entries []service.EntryRow) error {
	p, err := t.download(ctx, t.ws.Fetch, rawURL, alias, nil)
	if err != nil {
		return err
	}
	return t.archiver.ShouldContainExactly(ctx, p, entries)
}
