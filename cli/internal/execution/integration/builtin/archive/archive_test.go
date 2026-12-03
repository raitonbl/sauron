package archive

import (
	"bytes"
	"cmp"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
)

func TestArchiverSafety(t *testing.T) {
	readme := member{name: "README.md", body: "x"}
	tests := []struct {
		name    string
		limits  config.Archive
		members []member
		openErr error
		walkErr error
		content string
		wantErr error
	}{
		{name: "a safe archive", members: standard},
		{name: "an empty archive", wantErr: expect.ErrNotMet},
		{name: "not a supported archive", members: standard, content: "hello, world", wantErr: errUnsupported},
		{name: "a file too short for the magic bytes", members: standard, content: "FA", wantErr: errUnsupported},
		{name: "a parent folder", members: []member{readme, {name: "../evil"}}, wantErr: errUnsafeEntry},
		{name: "a nested parent folder", members: []member{readme, {name: "a/../../evil"}}, wantErr: errUnsafeEntry},
		{name: "a parent folder that cleans away", members: []member{readme, {name: "a/../b"}}, wantErr: errUnsafeEntry},
		{name: "a parent folder with backslashes", members: []member{readme, {name: `a\..\..\evil`}}, wantErr: errUnsafeEntry},
		{name: "an absolute path", members: []member{readme, {name: "/etc/passwd"}}, wantErr: errUnsafeEntry},
		{name: "a drive letter", members: []member{readme, {name: "C:/evil"}}, wantErr: errUnsafeEntry},
		{name: "a symbolic link", members: []member{readme, {name: "link", mode: fs.ModeSymlink | 0o777}}, wantErr: errUnsafeEntry},
		{name: "a hard link", members: []member{readme, {name: "link", mode: fs.ModeIrregular}}, wantErr: errUnsafeEntry},
		{name: "a device", members: []member{readme, {name: "dev", mode: fs.ModeDevice}}, wantErr: errUnsafeEntry},
		{name: "a character device", members: []member{readme, {name: "tty", mode: fs.ModeDevice | fs.ModeCharDevice}}, wantErr: errUnsafeEntry},
		{name: "a named pipe", members: []member{readme, {name: "fifo", mode: fs.ModeNamedPipe}}, wantErr: errUnsafeEntry},
		{name: "a socket", members: []member{readme, {name: "sock", mode: fs.ModeSocket}}, wantErr: errUnsafeEntry},
		{name: "too many entries", limits: config.Archive{MaxEntries: 2}, members: standard, wantErr: errTooManyEntries},
		{name: "exactly max_entries", limits: config.Archive{MaxEntries: 3}, members: standard},
		{name: "metadata counts toward max_entries", limits: config.Archive{MaxEntries: 3}, members: append([]member{{name: "g", meta: true}}, standard...), wantErr: errTooManyEntries},
		{name: "metadata is not checked as an entry", members: []member{{name: "../g", mode: fs.ModeIrregular, meta: true}, readme}},
		{name: "metadata is not an entry", members: []member{{name: "README.md", meta: true}}, wantErr: expect.ErrNotMet},
		{name: "an archive the format cannot open", openErr: errBoom, wantErr: errBoom},
		{name: "an archive the format cannot walk", members: standard, walkErr: errBoom, wantErr: errBoom},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			if tc.content == "" {
				tc.content = "FAKE"
			}
			a, path := New(tc.limits, newFormat("fake", "FAKE", walking(tc.members, tc.walkErr), tc.openErr)), writeFile(t, tc.content)

			// Act
			err := a.ShouldContainEntry(t.Context(), path, "README.md")

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.True(t, strings.HasPrefix(err.Error(), "archive: "+path+": "), err.Error())
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestArchiverBudget(t *testing.T) {
	entry := func(ctx context.Context, a *Archiver, path string) error {
		return a.ShouldContainEntry(ctx, path, "README.md")
	}
	extract := func(ctx context.Context, a *Archiver, path string) error {
		return a.Extract(ctx, path, "README.md", io.Discard)
	}
	tests := []struct {
		name     string
		limits   config.Archive
		inflated string
		// Standard's members when nil.
		members []member
		op      func(ctx context.Context, a *Archiver, path string) error
		wantErr error
	}{
		{name: "one walk inflating exactly max_extracted_size", limits: config.Archive{MaxExtractedSize: 5}, inflated: "hello", op: entry},
		{name: "one walk inflating over max_extracted_size", limits: config.Archive{MaxExtractedSize: 4}, inflated: "hello", op: entry, wantErr: errTooLarge},
		{name: "Extract's two walks and its entry within one budget", limits: config.Archive{MaxExtractedSize: 15}, inflated: "hello", op: extract},
		{name: "Extract's two walks and its entry over one budget", limits: config.Archive{MaxExtractedSize: 14}, inflated: "hello", op: extract, wantErr: errTooLarge},
		{name: "an entry read without inflating counts only its bytes", limits: config.Archive{MaxExtractedSize: 5}, op: extract},
		{name: "no limit", inflated: "hello", op: extract},
		{
			name: "an entry a streaming format makes up without inflating counts its bytes", limits: config.Archive{MaxExtractedSize: 8}, inflated: "x",
			members: []member{{name: "README.md", content: strings.NewReader("made-up zeros")}}, op: extract, wantErr: errTooLarge,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			members := tc.members
			if members == nil {
				members = standard
			}
			a := New(tc.limits, newFormat("fake", "FAKE", inflating(tc.inflated, members, nil), nil))
			path := writeFile(t, "FAKE")

			// Act
			err := tc.op(t.Context(), a, path)

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestArchiverMissingFile(t *testing.T) {
	// Arrange
	a, _ := arrange(t, config.Archive{}, standard...)

	// Act
	err := a.ShouldContainEntry(t.Context(), filepath.Join(t.TempDir(), "absent.fake"), "README.md")

	// Assert
	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.True(t, strings.HasPrefix(err.Error(), "archive: "), err.Error())
}

func TestArchiverDetect(t *testing.T) {
	listing := newFormat("listing", "AB", walking(standard, nil), nil)
	empty := newFormat("empty", "A", walking(nil, nil), nil)
	tests := []struct {
		name    string
		formats []Format
		wantErr error
		wantMsg string
	}{
		{name: "the first format that accepts", formats: []Format{listing, empty}},
		{name: "in the order given", formats: []Format{empty, listing}, wantErr: expect.ErrNotMet},
		{name: "a format that refuses is skipped", formats: []Format{newFormat("other", "Z", walking(nil, nil), nil), listing}},
		{name: "the whole file once no head is accepted", formats: []Format{newFormat("other", "Z", walking(nil, nil), nil), newTailDetector("tail", "Z", true, walking(standard, nil))}},
		{name: "every head before the whole file", formats: []Format{newTailDetector("tail", "Z", true, walking(nil, nil)), listing}},
		{
			name:    "a whole file no format accepts",
			formats: []Format{newTailDetector("zip", "Z", false, walking(nil, nil)), newFormat("tar", "T", walking(nil, nil), nil)},
			wantErr: errUnsupported, wantMsg: "not a supported archive (zip, tar)",
		},
		{
			name:    "no format accepts",
			formats: []Format{newFormat("zip", "Z", walking(nil, nil), nil), newFormat("tar", "T", walking(nil, nil), nil)},
			wantErr: errUnsupported, wantMsg: "not a supported archive (zip, tar)",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := New(config.Archive{}, tc.formats...), writeFile(t, "ABC")

			// Act
			err := a.ShouldContainEntry(t.Context(), path, "README.md")

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Contains(t, err.Error(), tc.wantMsg)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestArchiverShouldContainEntry(t *testing.T) {
	tests := []struct {
		name    string
		members []member
		entry   string
		wantErr error
	}{
		{name: "a file entry", members: standard, entry: "bin/app"},
		{name: "a missing entry", members: standard, entry: "bin/other", wantErr: expect.ErrNotMet},
		{name: "a directory entry is ignored", members: standard, entry: "bin/", wantErr: expect.ErrNotMet},
		{name: "a glob is not expanded", members: standard, entry: "bin/*", wantErr: expect.ErrNotMet},
		{name: "a name with a leading ./", members: []member{{name: "./bin/app"}}, entry: "bin/app"},
		{name: "a name that cleans", members: []member{{name: "bin//app"}}, entry: "bin/app"},
		{name: "a file named with a trailing /", members: []member{{name: "bin/app/"}}, entry: "bin/app"},
		{name: "a directory without a trailing /", members: []member{{name: "bin", mode: fs.ModeDir}}, entry: "bin", wantErr: expect.ErrNotMet},
		{name: "the contents are not read", members: []member{{name: "bin/app", content: iotest.ErrReader(errBoom)}}, entry: "bin/app"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := arrange(t, config.Archive{}, tc.members...)

			// Act
			err := a.ShouldContainEntry(t.Context(), path, tc.entry)

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestArchiverShouldNotContainEntry(t *testing.T) {
	tests := []struct {
		name    string
		entry   string
		wantErr error
	}{
		{name: "a missing entry", entry: "bin/other"},
		{name: "a directory entry is ignored", entry: "bin/"},
		{name: "a file entry", entry: "README.md", wantErr: expect.ErrNotMet},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := arrange(t, config.Archive{}, standard...)

			// Act
			err := a.ShouldNotContainEntry(t.Context(), path, tc.entry)

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestArchiverShouldContain(t *testing.T) {
	tests := []struct {
		name    string
		limits  config.Archive
		members []member
		rows    func(t *testing.T) []service.EntryRow
		wantErr error
	}{
		{name: "every row matches", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "bin/*", nil, ""), row(t, "README.md", new(int64(5)), sum("hello"))}
		}},
		{name: "a subset of the entries", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "*.md", nil, "")}
		}},
		{name: "a glob matching no entry", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "bin/*", nil, ""), row(t, "*.txt", nil, "")}
		}, wantErr: expect.ErrNotMet},
		{name: "a glob matching only a directory", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "bin/", nil, "")}
		}, wantErr: expect.ErrNotMet},
		{name: "a size that differs", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "README.md", new(int64(6)), "")}
		}, wantErr: expect.ErrNotMet},
		{name: "a digest that differs", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "README.md", nil, sum("bye"))}
		}, wantErr: expect.ErrNotMet},
		{name: "a size and digest held by one of the matches", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "*", new(int64(6)), sum("binary"))}
		}},
		{name: "the last of two entries of one name", members: []member{{name: "README.md", body: "bye"}, {name: "./README.md", body: "hello"}}, rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "README.md", new(int64(5)), sum("hello"))}
		}},
		{name: "not the first of two entries of one name", members: []member{{name: "README.md", body: "hello"}, {name: "README.md", body: "bye"}}, rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "README.md", new(int64(5)), "")}
		}, wantErr: expect.ErrNotMet},
		{name: "the content read across rows over max_extracted_size", limits: config.Archive{MaxExtractedSize: 10}, rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "bin/app", new(int64(6)), ""), row(t, "README.md", new(int64(5)), "")}
		}, wantErr: errTooLarge},
		{name: "an entry read once for several rows", limits: config.Archive{MaxExtractedSize: 6}, rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "bin/app", new(int64(6)), ""), row(t, "bin/*", nil, sum("binary"))}
		}},
		{name: "a glob alone reads nothing", limits: config.Archive{MaxExtractedSize: 1}, rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "*", nil, "")}
		}},
		{name: "an entry no row checks is not read", members: []member{{name: "bin/app", content: iotest.ErrReader(errBoom)}, {name: "README.md", body: "hello"}}, rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "bin/*", nil, ""), row(t, "*.md", new(int64(5)), "")}
		}},
		{name: "an entry that fails to read", members: []member{{name: "README.md", content: iotest.ErrReader(errBoom)}}, rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "README.md", new(int64(5)), "")}
		}, wantErr: errBoom},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			if tc.members == nil {
				tc.members = standard
			}
			a, path := arrange(t, tc.limits, tc.members...)

			// Act
			err := a.ShouldContain(t.Context(), path, tc.rows(t))

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestArchiverShouldContainExactly(t *testing.T) {
	tests := []struct {
		name    string
		rows    func(t *testing.T) []service.EntryRow
		wantErr error
	}{
		{name: "every entry matched, the directory ignored", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "bin/app", nil, ""), row(t, "README.md", nil, "")}
		}},
		{name: "one glob for every entry", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "*", nil, "")}
		}},
		{name: "an entry matched by no row", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "bin/*", nil, "")}
		}, wantErr: expect.ErrNotMet},
		{name: "an entry whose glob matches but whose size differs", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "bin/*", nil, ""), row(t, "*", new(int64(6)), "")}
		}, wantErr: expect.ErrNotMet},
		{name: "a row matching no entry", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "*", nil, ""), row(t, "*.txt", nil, "")}
		}, wantErr: expect.ErrNotMet},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := arrange(t, config.Archive{}, standard...)

			// Act
			err := a.ShouldContainExactly(t.Context(), path, tc.rows(t))

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestArchiverShouldNotContain(t *testing.T) {
	tests := []struct {
		name    string
		rows    func(t *testing.T) []service.EntryRow
		wantErr error
	}{
		{name: "no row matches", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "*.txt", nil, ""), row(t, "bin/", nil, "")}
		}},
		{name: "a glob matching with a size that differs", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "README.md", new(int64(1)), "")}
		}},
		{name: "a row that matches", rows: func(t *testing.T) []service.EntryRow {
			return []service.EntryRow{row(t, "*.txt", nil, ""), row(t, "bin/*", nil, sum("binary"))}
		}, wantErr: expect.ErrNotMet},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := arrange(t, config.Archive{}, standard...)

			// Act
			err := a.ShouldNotContain(t.Context(), path, tc.rows(t))

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestArchiverRead(t *testing.T) {
	zeros := string(make([]byte, 1<<20))
	tests := []struct {
		name    string
		limits  config.Archive
		members []member
		entry   string
		// Bytes use reads, all of them when 0; useErr is what use returns after.
		read    int64
		useErr  error
		want    string
		wantErr error
		wantMsg string
	}{
		{name: "a file entry", entry: "README.md", want: "hello"},
		{name: "exactly max_extracted_size", limits: config.Archive{MaxExtractedSize: 5}, entry: "README.md", want: "hello"},
		{name: "over max_extracted_size", limits: config.Archive{MaxExtractedSize: 4}, entry: "README.md", wantErr: errTooLarge},
		{name: "a missing entry", entry: "absent", wantErr: expect.ErrNotMet},
		{name: "a directory entry", entry: "bin/", wantErr: expect.ErrNotMet},
		{name: "a bomb over the limit", limits: config.Archive{MaxExtractedSize: 1 << 10}, members: []member{{name: "bomb", body: zeros}}, entry: "bomb", wantErr: errTooLarge},
		{name: "a bomb declaring fewer bytes than it holds", limits: config.Archive{MaxExtractedSize: 1 << 10}, members: []member{{name: "bomb", body: zeros}}, entry: "bomb", wantErr: errTooLarge},
		{name: "an unsafe entry elsewhere", members: []member{{name: "README.md", body: "x"}, {name: "../evil"}}, entry: "README.md", wantErr: errUnsafeEntry},
		{name: "only the entry is read", members: []member{{name: "a", content: iotest.ErrReader(errBoom)}, {name: "README.md", body: "hello"}, {name: "b", content: iotest.ErrReader(errBoom)}}, entry: "README.md", want: "hello"},
		{name: "the last of two entries of one name", members: []member{{name: "README.md", body: "bye"}, {name: "./README.md", body: "hello"}}, entry: "README.md", want: "hello"},
		{name: "an entry that fails to read", members: []member{{name: "README.md", content: iotest.ErrReader(errBoom)}}, entry: "README.md", wantErr: errBoom, wantMsg: "README.md: boom"},
		{name: "use may stop before the end", entry: "README.md", read: 2, want: "he"},
		{name: "use stopping within max_extracted_size of a larger entry", limits: config.Archive{MaxExtractedSize: 4}, entry: "README.md", read: 2, want: "he"},
		{name: "use failing names the entry", entry: "README.md", useErr: errBoom, wantErr: errBoom, wantMsg: "README.md: boom"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			if tc.members == nil {
				tc.members = standard
			}
			a, path := arrange(t, tc.limits, tc.members...)
			var got []byte

			// Act
			err := a.Read(t.Context(), path, tc.entry, func(r io.Reader) error {
				b, err := io.ReadAll(io.LimitReader(r, cmp.Or(tc.read, 1<<30)))
				got = b
				return cmp.Or(err, tc.useErr)
			})

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.ErrorContains(t, err, "archive: "+path+": "+tc.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(got))
		})
	}
}

func TestArchiverExtract(t *testing.T) {
	tests := []struct {
		name    string
		limits  config.Archive
		members []member
		entry   string
		want    string
		wantErr error
	}{
		{name: "a file entry", entry: "bin/app", want: "binary"},
		{name: "over max_extracted_size", limits: config.Archive{MaxExtractedSize: 5}, entry: "bin/app", wantErr: errTooLarge},
		{name: "a missing entry", entry: "absent", wantErr: expect.ErrNotMet},
		{name: "nothing written before an unsafe entry is seen", members: []member{{name: "bin/app", body: "binary"}, {name: "/etc/passwd"}}, entry: "bin/app", wantErr: errUnsafeEntry},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			if tc.members == nil {
				tc.members = standard
			}
			a, path := arrange(t, tc.limits, tc.members...)
			var w bytes.Buffer

			// Act
			err := a.Extract(t.Context(), path, tc.entry, &w)

			// Assert
			assert.Equal(t, tc.want, w.String())
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestArchiverContext(t *testing.T) {
	tests := []struct {
		name    string
		members func(cancel context.CancelFunc) []member
		wantMsg string
	}{
		{name: "a context cancelled before the call stops before the first entry",
			members: func(cancel context.CancelFunc) []member {
				cancel()
				return []member{{name: "README.md", content: iotest.ErrReader(errBoom)}}
			}},
		{name: "a context cancelled during an entry's read stops that read", wantMsg: "a: context canceled",
			members: func(cancel context.CancelFunc) []member {
				return []member{{name: "a", content: cancelling(cancel)}, {name: "README.md", content: iotest.ErrReader(errBoom)}}
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			a, path := arrange(t, config.Archive{}, tc.members(cancel)...)

			// Act
			err := a.ShouldContain(ctx, path, []service.EntryRow{row(t, "*", new(int64(1)), "")})

			// Assert
			require.ErrorIs(t, err, context.Canceled)
			assert.True(t, strings.HasPrefix(err.Error(), "archive: "+path+": "), err.Error())
			assert.Contains(t, err.Error(), tc.wantMsg)
		})
	}
}

type operation func(ctx context.Context, a *Archiver, path string) error

func TestArchiverCache(t *testing.T) {
	entry := func(ctx context.Context, a *Archiver, path string) error {
		return a.ShouldContainEntry(ctx, path, "README.md")
	}
	extract := func(name string) operation {
		return func(ctx context.Context, a *Archiver, path string) error {
			return a.Extract(ctx, path, name, io.Discard)
		}
	}
	table := func(size *int64) operation {
		return func(ctx context.Context, a *Archiver, path string) error {
			return a.ShouldContain(ctx, path, []service.EntryRow{row(t, "*.md", size, "")})
		}
	}
	cancelled := func(op operation) operation {
		return func(ctx context.Context, a *Archiver, path string) error {
			ctx, cancel := context.WithCancel(ctx)
			cancel()
			return op(ctx, a, path)
		}
	}
	resized := func(t *testing.T, path string) {
		info, err := os.Stat(path)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, []byte("FAKE!"), 0o600))
		require.NoError(t, os.Chtimes(path, info.ModTime(), info.ModTime()))
	}
	touched := func(t *testing.T, path string) {
		info, err := os.Stat(path)
		require.NoError(t, err)
		require.NoError(t, os.Chtimes(path, info.ModTime(), info.ModTime().Add(time.Hour)))
	}
	unsafe := []member{{name: "README.md", body: "x"}, {name: "../evil"}}
	tests := []struct {
		name                    string
		limits                  config.Archive
		inflated                string
		members                 []member
		walkErr                 error
		first, second           operation
		changeBetweenOperations func(t *testing.T, path string)
		wantWalks               int
		wantErr                 error
	}{
		{name: "an entry sentence reuses the check", first: entry, second: entry},
		{name: "a table of names reuses the check", first: entry, second: table(nil)},
		{name: "a table checking content walks again", first: entry, second: table(new(int64(5))), wantWalks: 1},
		{name: "Read reuses the check and walks once, to the entry", first: entry, second: extract("README.md"), wantWalks: 1},
		{name: "Read's own check is reused", first: extract("README.md"), second: extract("README.md"), wantWalks: 1},
		{name: "a missing entry is known without a walk", first: entry, second: extract("absent"), wantErr: expect.ErrNotMet},
		{name: "an unsafe archive stays refused without a walk", members: unsafe, first: entry, second: extract("README.md"), wantErr: errUnsafeEntry},
		{name: "too many entries stay refused without a walk", limits: config.Archive{MaxEntries: 2}, first: entry, second: entry, wantErr: errTooManyEntries},
		{name: "an archive inflating past the budget stays refused", limits: config.Archive{MaxExtractedSize: 4}, inflated: "hello", first: entry, second: entry, wantErr: errTooLarge},
		{
			name: "a reused check still counts toward the budget", limits: config.Archive{MaxExtractedSize: 14}, inflated: "hello",
			first: entry, second: extract("README.md"), wantWalks: 1, wantErr: errTooLarge,
		},
		{name: "a reused check within the budget", limits: config.Archive{MaxExtractedSize: 15}, inflated: "hello", first: entry, second: extract("README.md"), wantWalks: 1},
		{name: "a file of another size is checked again", first: entry, changeBetweenOperations: resized, second: entry, wantWalks: 1},
		{name: "a file of another mtime is checked again", first: entry, changeBetweenOperations: touched, second: entry, wantWalks: 1},
		{name: "a walk that failed otherwise is walked again", walkErr: errBoom, first: entry, second: entry, wantWalks: 1, wantErr: errBoom},
		{name: "a check the context stopped is walked again", first: cancelled(entry), second: entry, wantWalks: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			if tc.members == nil {
				tc.members = standard
			}
			format := newFormat("fake", "FAKE", inflating(tc.inflated, tc.members, tc.walkErr), nil)
			a, path := New(tc.limits, format), writeFile(t, "FAKE")
			_ = tc.first(t.Context(), a, path)
			if tc.changeBetweenOperations != nil {
				tc.changeBetweenOperations(t, path)
			}
			format.Calls = nil

			// Act
			err := tc.second(t.Context(), a, path)

			// Assert
			format.AssertNumberOfCalls(t, "Open", tc.wantWalks)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.True(t, strings.HasPrefix(err.Error(), "archive: "+path+": "), err.Error())
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestArchiverCacheIsPerArchiver(t *testing.T) {
	// Arrange
	format := newFormat("fake", "FAKE", walking(standard, nil), nil)
	path := writeFile(t, "FAKE")
	require.NoError(t, New(config.Archive{}, format).ShouldContainEntry(t.Context(), path, "README.md"))
	format.Calls = nil

	// Act
	err := New(config.Archive{}, format).ShouldContainEntry(t.Context(), path, "README.md")

	// Assert
	require.NoError(t, err)
	format.AssertNumberOfCalls(t, "Open", 1)
}
