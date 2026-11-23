package zip

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/hex"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// member is one entry of an archive a test builds; a zero mode is a regular file.
type member struct {
	name string
	body string
	mode fs.FileMode
}

func writeZip(t *testing.T, members ...member) string {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, m := range members {
		h := &zip.FileHeader{Name: m.name, Method: zip.Deflate}
		if m.mode != 0 {
			h.SetMode(m.mode)
		}
		fw, err := w.CreateHeader(h)
		require.NoError(t, err)
		_, err = fw.Write([]byte(m.body))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return writeFile(t, buf.Bytes())
}

// writeLyingZip writes one entry whose header declares fewer bytes than its content holds.
func writeLyingZip(t *testing.T, name string, body []byte, declared uint64) string {
	t.Helper()
	var compressed bytes.Buffer
	fw, err := flate.NewWriter(&compressed, flate.BestCompression)
	require.NoError(t, err)
	_, err = fw.Write(body)
	require.NoError(t, err)
	require.NoError(t, fw.Close())
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	raw, err := w.CreateRaw(&zip.FileHeader{
		Name: name, Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(body),
		CompressedSize64: uint64(compressed.Len()), UncompressedSize64: declared,
	})
	require.NoError(t, err)
	_, err = raw.Write(compressed.Bytes())
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return writeFile(t, buf.Bytes())
}

func writeFile(t *testing.T, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "archive.zip")
	require.NoError(t, os.WriteFile(path, content, 0o600))
	return path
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

// standard is an archive of two files under a folder, with the folder's own entry.
func standard(t *testing.T) string {
	t.Helper()
	return writeZip(t,
		member{name: "bin/"},
		member{name: "bin/app", body: "binary"},
		member{name: "README.md", body: "hello"},
	)
}

func TestArchiverSafety(t *testing.T) {
	tests := []struct {
		name    string
		limits  config.Archive
		path    func(t *testing.T) string
		wantErr error
	}{
		{name: "a safe archive", path: standard},
		{name: "an empty archive", path: func(t *testing.T) string { return writeZip(t) }, wantErr: expect.ErrNotMet},
		{name: "not a zip", path: func(t *testing.T) string { return writeFile(t, []byte("hello, world")) }, wantErr: errNotZip},
		{name: "a file too short for the magic bytes", path: func(t *testing.T) string { return writeFile(t, []byte("PK")) }, wantErr: errNotZip},
		{name: "a parent folder", path: func(t *testing.T) string {
			return writeZip(t, member{name: "README.md", body: "x"}, member{name: "../evil", body: "x"})
		}, wantErr: errUnsafeEntry},
		{name: "a nested parent folder", path: func(t *testing.T) string {
			return writeZip(t, member{name: "README.md", body: "x"}, member{name: "a/../../evil", body: "x"})
		}, wantErr: errUnsafeEntry},
		{name: "a parent folder with backslashes", path: func(t *testing.T) string {
			return writeZip(t, member{name: "README.md", body: "x"}, member{name: `a\..\..\evil`, body: "x"})
		}, wantErr: errUnsafeEntry},
		{name: "an absolute path", path: func(t *testing.T) string {
			return writeZip(t, member{name: "README.md", body: "x"}, member{name: "/etc/passwd", body: "x"})
		}, wantErr: errUnsafeEntry},
		{name: "a drive letter", path: func(t *testing.T) string {
			return writeZip(t, member{name: "README.md", body: "x"}, member{name: "C:/evil", body: "x"})
		}, wantErr: errUnsafeEntry},
		{name: "a symbolic link", path: func(t *testing.T) string {
			return writeZip(t, member{name: "README.md", body: "x"}, member{name: "link", body: "/etc/passwd", mode: fs.ModeSymlink | 0o777})
		}, wantErr: errUnsafeEntry},
		{name: "too many entries", limits: config.Archive{MaxEntries: 2}, path: standard, wantErr: errTooManyEntries},
		{name: "exactly max_entries", limits: config.Archive{MaxEntries: 3}, path: standard},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a := New(tc.limits)
			path := tc.path(t)

			// Act
			err := a.ShouldContainEntry(path, "README.md")

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.True(t, strings.HasPrefix(err.Error(), "zip: "), err.Error())
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestArchiverMissingFile(t *testing.T) {
	// Arrange
	a := New(config.Archive{})

	// Act
	err := a.ShouldContainEntry(filepath.Join(t.TempDir(), "absent.zip"), "README.md")

	// Assert
	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestArchiverShouldContainEntry(t *testing.T) {
	tests := []struct {
		name    string
		entry   string
		wantErr error
	}{
		{name: "a file entry", entry: "bin/app"},
		{name: "a missing entry", entry: "bin/other", wantErr: expect.ErrNotMet},
		{name: "a directory entry is ignored", entry: "bin/", wantErr: expect.ErrNotMet},
		{name: "a glob is not expanded", entry: "bin/*", wantErr: expect.ErrNotMet},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := New(config.Archive{}), standard(t)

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
			a, path := New(config.Archive{}), standard(t)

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
		{name: "the content read across rows over max_extracted_size", limits: config.Archive{MaxExtractedSize: 10}, rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "bin/app", ptr(6), ""), row(t, "README.md", ptr(5), "")}
		}, wantErr: errTooLarge},
		{name: "an entry read once for several rows", limits: config.Archive{MaxExtractedSize: 6}, rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "bin/app", ptr(6), ""), row(t, "bin/*", nil, sum("binary"))}
		}},
		{name: "a glob alone reads nothing", limits: config.Archive{MaxExtractedSize: 1}, rows: func(t *testing.T) []service.Entry {
			return []service.Entry{row(t, "*", nil, "")}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := New(tc.limits), standard(t)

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
			a, path := New(config.Archive{}), standard(t)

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
			a, path := New(config.Archive{}), standard(t)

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
	zeros := make([]byte, 1<<20)
	tests := []struct {
		name    string
		limits  config.Archive
		path    func(t *testing.T) string
		entry   string
		want    string
		wantErr error
	}{
		{name: "a file entry", path: standard, entry: "README.md", want: "hello"},
		{name: "exactly max_extracted_size", limits: config.Archive{MaxExtractedSize: 5}, path: standard, entry: "README.md", want: "hello"},
		{name: "over max_extracted_size", limits: config.Archive{MaxExtractedSize: 4}, path: standard, entry: "README.md", wantErr: errTooLarge},
		{name: "a missing entry", path: standard, entry: "absent", wantErr: expect.ErrNotMet},
		{name: "a directory entry", path: standard, entry: "bin/", wantErr: expect.ErrNotMet},
		{name: "a bomb over the limit", limits: config.Archive{MaxExtractedSize: 1 << 10}, path: func(t *testing.T) string {
			return writeZip(t, member{name: "bomb", body: string(zeros)})
		}, entry: "bomb", wantErr: errTooLarge},
		{name: "a bomb declaring fewer bytes than it holds", limits: config.Archive{MaxExtractedSize: 1 << 10}, path: func(t *testing.T) string {
			return writeLyingZip(t, "bomb", zeros, 10)
		}, entry: "bomb", wantErr: zip.ErrFormat},
		{name: "a bomb declaring fewer bytes than it holds, without a limit", path: func(t *testing.T) string {
			return writeLyingZip(t, "bomb", zeros, 10)
		}, entry: "bomb", wantErr: zip.ErrFormat},
		// Not refused as too large: the integrity check fails on the bytes read.
		{name: "a declared size over the limit is not trusted", limits: config.Archive{MaxExtractedSize: 5}, path: func(t *testing.T) string {
			return writeLyingZip(t, "small", []byte("hello"), 1<<40)
		}, entry: "small", wantErr: io.ErrUnexpectedEOF},
		{name: "an unsafe entry elsewhere", path: func(t *testing.T) string {
			return writeZip(t, member{name: "README.md", body: "x"}, member{name: "../evil", body: "x"})
		}, entry: "README.md", wantErr: errUnsafeEntry},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := New(tc.limits), tc.path(t)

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
		entry   string
		want    string
		wantErr error
	}{
		{name: "a file entry", entry: "bin/app", want: "binary"},
		{name: "over max_extracted_size", limits: config.Archive{MaxExtractedSize: 5}, entry: "bin/app", wantErr: errTooLarge},
		{name: "a missing entry", entry: "absent", wantErr: expect.ErrNotMet},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := New(tc.limits), standard(t)
			var w bytes.Buffer

			// Act
			err := a.Extract(path, tc.entry, &w)

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, w.String())
		})
	}
}
