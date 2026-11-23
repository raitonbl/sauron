package archive

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

var errBoom = errors.New("boom")

// fake is a Format whose archives are its magic followed by anything; what it lists is
// set by the test, not read from the file.
type fake struct {
	name    string
	magic   string
	members []member
	openErr error
	walkErr error
	// inflated is what each walk inflates before the entries, as a compressed format
	// inflates headers and bodies no one reads.
	inflated string
}

// member is one entry of a fake archive; a zero mode is a regular file, a zero size is
// the body's.
type member struct {
	name    string
	body    string
	mode    fs.FileMode
	size    int64
	meta    bool
	readErr error
}

func (f fake) Name() string { return f.name }

func (f fake) Detect(head []byte) bool { return bytes.HasPrefix(head, []byte(f.magic)) }

func (f fake) Open(_ io.ReaderAt, _ int64, limit int64) (Reader, error) {
	if f.openErr != nil {
		return nil, f.openErr
	}
	return fakeReader{f: f, limit: limit}, nil
}

type fakeReader struct {
	f     fake
	limit int64
}

func (r fakeReader) Walk(fn func(Entry, io.Reader) error) error {
	if _, err := io.Copy(io.Discard, Limit(strings.NewReader(r.f.inflated), r.limit)); err != nil {
		return err
	}
	for _, m := range r.f.members {
		size := m.size
		if size == 0 {
			size = int64(len(m.body))
		}
		var content io.Reader = strings.NewReader(m.body)
		if m.readErr != nil {
			content = iotest.ErrReader(m.readErr)
		}
		if err := fn(Entry{Name: m.name, Mode: m.mode, Size: size, Meta: m.meta}, content); err != nil {
			return err
		}
	}
	return r.f.walkErr
}

func (fakeReader) Close() error { return nil }

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "archive.fake")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

// arrange is an Archiver of the one fake format listing members, and an archive of it.
func arrange(t *testing.T, limits config.Archive, members ...member) (*Archiver, string) {
	t.Helper()
	return New(limits, fake{name: "fake", magic: "FAKE", members: members}), writeFile(t, "FAKE")
}

// standard is an archive of two files under a folder, with the folder's own entry.
var standard = []member{
	{name: "bin/", mode: fs.ModeDir},
	{name: "bin/app", body: "binary"},
	{name: "README.md", body: "hello"},
}

func sum(s string) string {
	d := sha256.Sum256([]byte(s))
	return hex.EncodeToString(d[:])
}

func row(t *testing.T, glob string, size *int64, sha string) service.Entry {
	t.Helper()
	g, err := step.ParseGlob(glob)
	require.NoError(t, err)
	e := service.Entry{Glob: g, SHA256: sha}
	if size != nil {
		s := step.Size(*size)
		e.Size = &s
	}
	return e
}

func ptr(n int64) *int64 { return &n }

func TestArchiverSafety(t *testing.T) {
	readme := member{name: "README.md", body: "x"}
	tests := []struct {
		name    string
		limits  config.Archive
		format  fake
		content string
		wantErr error
	}{
		{name: "a safe archive", format: fake{members: standard}},
		{name: "an empty archive", format: fake{}, wantErr: expect.ErrNotMet},
		{name: "not a supported archive", format: fake{members: standard}, content: "hello, world", wantErr: errUnsupported},
		{name: "a file too short for the magic bytes", format: fake{members: standard}, content: "FA", wantErr: errUnsupported},
		{name: "a parent folder", format: fake{members: []member{readme, {name: "../evil"}}}, wantErr: errUnsafeEntry},
		{name: "a nested parent folder", format: fake{members: []member{readme, {name: "a/../../evil"}}}, wantErr: errUnsafeEntry},
		{name: "a parent folder that cleans away", format: fake{members: []member{readme, {name: "a/../b"}}}, wantErr: errUnsafeEntry},
		{name: "a parent folder with backslashes", format: fake{members: []member{readme, {name: `a\..\..\evil`}}}, wantErr: errUnsafeEntry},
		{name: "an absolute path", format: fake{members: []member{readme, {name: "/etc/passwd"}}}, wantErr: errUnsafeEntry},
		{name: "a drive letter", format: fake{members: []member{readme, {name: "C:/evil"}}}, wantErr: errUnsafeEntry},
		{name: "a symbolic link", format: fake{members: []member{readme, {name: "link", mode: fs.ModeSymlink | 0o777}}}, wantErr: errUnsafeEntry},
		{name: "a hard link", format: fake{members: []member{readme, {name: "link", mode: fs.ModeIrregular}}}, wantErr: errUnsafeEntry},
		{name: "a device", format: fake{members: []member{readme, {name: "dev", mode: fs.ModeDevice}}}, wantErr: errUnsafeEntry},
		{name: "a character device", format: fake{members: []member{readme, {name: "tty", mode: fs.ModeDevice | fs.ModeCharDevice}}}, wantErr: errUnsafeEntry},
		{name: "a named pipe", format: fake{members: []member{readme, {name: "fifo", mode: fs.ModeNamedPipe}}}, wantErr: errUnsafeEntry},
		{name: "a socket", format: fake{members: []member{readme, {name: "sock", mode: fs.ModeSocket}}}, wantErr: errUnsafeEntry},
		{name: "too many entries", limits: config.Archive{MaxEntries: 2}, format: fake{members: standard}, wantErr: errTooManyEntries},
		{name: "exactly max_entries", limits: config.Archive{MaxEntries: 3}, format: fake{members: standard}},
		{name: "metadata counts toward max_entries", limits: config.Archive{MaxEntries: 3}, format: fake{members: append([]member{{name: "g", meta: true}}, standard...)}, wantErr: errTooManyEntries},
		{name: "metadata is not checked as an entry", format: fake{members: []member{{name: "../g", mode: fs.ModeIrregular, meta: true}, readme}}},
		{name: "metadata is not an entry", format: fake{members: []member{{name: "README.md", meta: true}}}, wantErr: expect.ErrNotMet},
		{name: "an archive the format cannot open", format: fake{openErr: errBoom}, wantErr: errBoom},
		{name: "an archive the format cannot walk", format: fake{members: standard, walkErr: errBoom}, wantErr: errBoom},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			tc.format.name, tc.format.magic = "fake", "FAKE"
			if tc.content == "" {
				tc.content = "FAKE"
			}
			a, path := New(tc.limits, tc.format), writeFile(t, tc.content)

			// Act
			err := a.ShouldContainEntry(path, "README.md")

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

// TestArchiverInflatedLimit checks a format is opened with max_extracted_size, which
// bounds what each walk inflates, read or not.
func TestArchiverInflatedLimit(t *testing.T) {
	tests := []struct {
		name    string
		limits  config.Archive
		wantErr error
	}{
		{name: "exactly max_extracted_size", limits: config.Archive{MaxExtractedSize: 5}},
		{name: "over max_extracted_size", limits: config.Archive{MaxExtractedSize: 4}, wantErr: errTooLarge},
		{name: "no limit", limits: config.Archive{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a := New(tc.limits, fake{name: "fake", magic: "FAKE", members: standard, inflated: "hello"})
			path := writeFile(t, "FAKE")

			// Act
			errEntry := a.ShouldContainEntry(path, "README.md")
			// Extract walks twice; each walk has its own limit.
			errExtract := a.Extract(path, "README.md", io.Discard)

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, errEntry, tc.wantErr)
				require.ErrorIs(t, errExtract, tc.wantErr)
				return
			}
			require.NoError(t, errEntry)
			require.NoError(t, errExtract)
		})
	}
}

func TestArchiverMissingFile(t *testing.T) {
	// Arrange
	a, _ := arrange(t, config.Archive{}, standard...)

	// Act
	err := a.ShouldContainEntry(filepath.Join(t.TempDir(), "absent.fake"), "README.md")

	// Assert
	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.True(t, strings.HasPrefix(err.Error(), "archive: "), err.Error())
}

func TestArchiverDetect(t *testing.T) {
	listing := fake{name: "listing", magic: "AB", members: standard}
	empty := fake{name: "empty", magic: "A"}
	tests := []struct {
		name    string
		formats []Format
		wantErr error
		wantMsg string
	}{
		{name: "the first format that accepts", formats: []Format{listing, empty}},
		{name: "in the order given", formats: []Format{empty, listing}, wantErr: expect.ErrNotMet},
		{name: "a format that refuses is skipped", formats: []Format{fake{name: "other", magic: "Z"}, listing}},
		{
			name:    "no format accepts",
			formats: []Format{fake{name: "zip", magic: "Z"}, fake{name: "tar", magic: "T"}},
			wantErr: errUnsupported, wantMsg: "not a supported archive (zip, tar)",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := New(config.Archive{}, tc.formats...), writeFile(t, "ABC")

			// Act
			err := a.ShouldContainEntry(path, "README.md")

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
		{name: "the contents are not read", members: []member{{name: "bin/app", readErr: errBoom}}, entry: "bin/app"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := arrange(t, config.Archive{}, tc.members...)

			// Act
			err := a.ShouldContainEntry(path, tc.entry)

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
			err := a.ShouldNotContainEntry(path, tc.entry)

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
		rows    func(t *testing.T) []service.Entry
		wantErr error
	}{
		{name: "every row matches", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "bin/*", nil, ""), row(t, "README.md", ptr(5), sum("hello"))}
		}},
		{name: "a subset of the entries", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "*.md", nil, "")}
		}},
		{name: "a glob matching no entry", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "bin/*", nil, ""), row(t, "*.txt", nil, "")}
		}, wantErr: expect.ErrNotMet},
		{name: "a glob matching only a directory", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "bin/", nil, "")}
		}, wantErr: expect.ErrNotMet},
		{name: "a size that differs", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "README.md", ptr(6), "")}
		}, wantErr: expect.ErrNotMet},
		{name: "a digest that differs", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "README.md", nil, sum("bye"))}
		}, wantErr: expect.ErrNotMet},
		{name: "a size and digest held by one of the matches", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "*", ptr(6), sum("binary"))}
		}},
		{name: "the size read, not the size declared", members: []member{{name: "README.md", body: "hello", size: 6}}, rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "README.md", ptr(5), "")}
		}},
		{name: "the last of two entries of one name", members: []member{{name: "README.md", body: "bye"}, {name: "./README.md", body: "hello"}}, rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "README.md", ptr(5), sum("hello"))}
		}},
		{name: "not the first of two entries of one name", members: []member{{name: "README.md", body: "hello"}, {name: "README.md", body: "bye"}}, rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "README.md", ptr(5), "")}
		}, wantErr: expect.ErrNotMet},
		{name: "the content read across rows over max_extracted_size", limits: config.Archive{MaxExtractedSize: 10}, rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "bin/app", ptr(6), ""), row(t, "README.md", ptr(5), "")}
		}, wantErr: errTooLarge},
		{name: "an entry read once for several rows", limits: config.Archive{MaxExtractedSize: 6}, rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "bin/app", ptr(6), ""), row(t, "bin/*", nil, sum("binary"))}
		}},
		{name: "a glob alone reads nothing", limits: config.Archive{MaxExtractedSize: 1}, rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "*", nil, "")}
		}},
		{name: "an entry no row checks is not read", members: []member{{name: "bin/app", readErr: errBoom}, {name: "README.md", body: "hello"}}, rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "bin/*", nil, ""), row(t, "*.md", ptr(5), "")}
		}},
		{name: "an entry that fails to read", members: []member{{name: "README.md", readErr: errBoom}}, rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "README.md", ptr(5), "")}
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
			err := a.ShouldContain(path, tc.rows(t))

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
		rows    func(t *testing.T) []service.Entry
		wantErr error
	}{
		{name: "every entry matched, the directory ignored", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "bin/app", nil, ""), row(t, "README.md", nil, "")}
		}},
		{name: "one glob for every entry", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "*", nil, "")}
		}},
		{name: "an entry matched by no row", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "bin/*", nil, "")}
		}, wantErr: expect.ErrNotMet},
		{name: "an entry whose glob matches but whose size differs", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "bin/*", nil, ""), row(t, "*", ptr(6), "")}
		}, wantErr: expect.ErrNotMet},
		{name: "a row matching no entry", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "*", nil, ""), row(t, "*.txt", nil, "")}
		}, wantErr: expect.ErrNotMet},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := arrange(t, config.Archive{}, standard...)

			// Act
			err := a.ShouldContainExactly(path, tc.rows(t))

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
		rows    func(t *testing.T) []service.Entry
		wantErr error
	}{
		{name: "no row matches", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "*.txt", nil, ""), row(t, "bin/", nil, "")}
		}},
		{name: "a glob matching with a size that differs", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "README.md", ptr(1), "")}
		}},
		{name: "a row that matches", rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "*.txt", nil, ""), row(t, "bin/*", nil, sum("binary"))}
		}, wantErr: expect.ErrNotMet},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := arrange(t, config.Archive{}, standard...)

			// Act
			err := a.ShouldNotContain(path, tc.rows(t))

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
		want    string
		wantErr error
	}{
		{name: "a file entry", entry: "README.md", want: "hello"},
		{name: "exactly max_extracted_size", limits: config.Archive{MaxExtractedSize: 5}, entry: "README.md", want: "hello"},
		{name: "over max_extracted_size", limits: config.Archive{MaxExtractedSize: 4}, entry: "README.md", wantErr: errTooLarge},
		{name: "a missing entry", entry: "absent", wantErr: expect.ErrNotMet},
		{name: "a directory entry", entry: "bin/", wantErr: expect.ErrNotMet},
		{name: "a bomb over the limit", limits: config.Archive{MaxExtractedSize: 1 << 10}, members: []member{{name: "bomb", body: zeros}}, entry: "bomb", wantErr: errTooLarge},
		{name: "a bomb declaring fewer bytes than it holds", limits: config.Archive{MaxExtractedSize: 1 << 10}, members: []member{{name: "bomb", body: zeros, size: 10}}, entry: "bomb", wantErr: errTooLarge},
		{name: "a declared size over the limit is not trusted", limits: config.Archive{MaxExtractedSize: 5}, members: []member{{name: "small", body: "hello", size: 1 << 40}}, entry: "small", want: "hello"},
		{name: "an unsafe entry elsewhere", members: []member{{name: "README.md", body: "x"}, {name: "../evil"}}, entry: "README.md", wantErr: errUnsafeEntry},
		{name: "only the entry is read", members: []member{{name: "a", readErr: errBoom}, {name: "README.md", body: "hello"}, {name: "b", readErr: errBoom}}, entry: "README.md", want: "hello"},
		{name: "the last of two entries of one name", members: []member{{name: "README.md", body: "bye"}, {name: "./README.md", body: "hello"}}, entry: "README.md", want: "hello"},
		{name: "an entry that fails to read", members: []member{{name: "README.md", readErr: errBoom}}, entry: "README.md", wantErr: errBoom},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			if tc.members == nil {
				tc.members = standard
			}
			a, path := arrange(t, tc.limits, tc.members...)

			// Act
			got, err := a.Read(path, tc.entry)

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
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
			err := a.Extract(path, tc.entry, &w)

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
