package zip

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
)

// member is one entry of an archive a test builds; a zero mode is a regular file.
type member struct {
	name string
	body string
	mode fs.FileMode
}

func zipOf(t *testing.T, members ...member) []byte {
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
	return buf.Bytes()
}

// lyingZipOf is one entry whose header declares another size than its content holds.
func lyingZipOf(t *testing.T, name string, body []byte, declared uint64) []byte {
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
	return buf.Bytes()
}

func writeFile(t *testing.T, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "archive.zip")
	require.NoError(t, os.WriteFile(path, content, 0o600))
	return path
}

// standard is an archive of two files under a folder, with the folder's own entry.
func standard(t *testing.T) []byte {
	t.Helper()
	return zipOf(t,
		member{name: "bin/"},
		member{name: "bin/app", body: "binary"},
		member{name: "README.md", body: "hello"},
	)
}

func TestFormatDetect(t *testing.T) {
	tests := []struct {
		name string
		head []byte
		want bool
	}{
		{name: "a first entry's local header", head: []byte("PK\x03\x04rest"), want: true},
		{name: "the end of an archive with no entry", head: []byte("PK\x05\x06rest"), want: true},
		{name: "a jar is a zip", head: []byte("PK\x03\x04META-INF/MANIFEST.MF"), want: true},
		{name: "another file", head: []byte("hello, world")},
		{name: "a head too short", head: []byte("PK")},
		{name: "no head", head: nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			f := Format{}

			// Act
			got := f.Detect(t.Context(), tc.head)

			// Assert
			assert.Equal(t, tc.want, got)
			assert.Equal(t, "zip", f.Name())
		})
	}
}

// prefixed is a zip behind a prefix, as an executable jar or a self-extracting zip is.
func prefixed(t *testing.T) []byte {
	t.Helper()
	return append([]byte("#!/bin/sh\nexec java -jar \"$0\" \"$@\"\n"), standard(t)...)
}

func TestFormatDetectFile(t *testing.T) {
	tests := []struct {
		name    string
		content func(t *testing.T) []byte
		want    bool
	}{
		{name: "a zip", content: standard, want: true},
		{name: "a zip behind a prefix", content: prefixed, want: true},
		{name: "an empty zip", content: func(t *testing.T) []byte { return zipOf(t) }, want: true},
		{name: "an insecure name is the engine's to refuse", content: func(t *testing.T) []byte {
			return zipOf(t, member{name: "../evil", body: "x"})
		}, want: true},
		{name: "another file", content: func(*testing.T) []byte { return []byte("hello, world") }},
		{name: "an empty file", content: func(*testing.T) []byte { return nil }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			content := tc.content(t)

			// Act
			got := Format{}.DetectFile(t.Context(), bytes.NewReader(content), int64(len(content)))

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

// walked is what a walk saw of one entry.
type walked struct {
	entry   archive.Entry
	content string
}

func TestFormatOpen(t *testing.T) {
	zeros := make([]byte, 1<<20)
	tests := []struct {
		name        string
		content     func(t *testing.T) []byte
		want        []walked
		wantOpenErr error
		wantReadErr error
	}{
		{name: "each entry once, in order, with its mode and size", content: standard, want: []walked{
			{entry: archive.Entry{Name: "bin/", Mode: fs.ModeDir | 0o666}},
			{entry: archive.Entry{Name: "bin/app", Mode: 0o666, Size: 6}, content: "binary"},
			{entry: archive.Entry{Name: "README.md", Mode: 0o666, Size: 5}, content: "hello"},
		}},
		{name: "a symbolic link", content: func(t *testing.T) []byte {
			return zipOf(t, member{name: "link", body: "/etc/passwd", mode: fs.ModeSymlink | 0o777})
		}, want: []walked{{entry: archive.Entry{Name: "link", Mode: fs.ModeSymlink | 0o777, Size: 11}, content: "/etc/passwd"}}},
		{name: "an unsafe name is walked as it is", content: func(t *testing.T) []byte {
			return zipOf(t, member{name: "../evil", body: "x"})
		}, want: []walked{{entry: archive.Entry{Name: "../evil", Mode: 0o666, Size: 1}, content: "x"}}},
		{name: "an empty archive", content: func(t *testing.T) []byte { return zipOf(t) }},
		{name: "not a zip", content: func(*testing.T) []byte { return []byte("hello, world") }, wantOpenErr: zip.ErrFormat},
		{name: "a bomb declaring fewer bytes than it holds", content: func(t *testing.T) []byte {
			return lyingZipOf(t, "bomb", zeros, 10)
		}, wantReadErr: zip.ErrFormat},
		{name: "a declared size over the content", content: func(t *testing.T) []byte {
			return lyingZipOf(t, "small", []byte("hello"), 1<<40)
		}, wantReadErr: io.ErrUnexpectedEOF},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			content := tc.content(t)
			var got []walked

			// Act
			r, err := Format{}.Open(t.Context(), bytes.NewReader(content), int64(len(content)), nil)
			if tc.wantOpenErr != nil {
				require.ErrorIs(t, err, tc.wantOpenErr)
				return
			}
			require.NoError(t, err)
			err = r.Walk(func(e archive.Entry, content io.Reader) error {
				b, err := io.ReadAll(content)
				got = append(got, walked{entry: e, content: string(b)})
				return err
			})

			// Assert
			require.NoError(t, r.Close())
			if tc.wantReadErr != nil {
				require.ErrorIs(t, err, tc.wantReadErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestFormatWalkError(t *testing.T) {
	// Arrange
	content := standard(t)
	r, err := Format{}.Open(t.Context(), bytes.NewReader(content), int64(len(content)), nil)
	require.NoError(t, err)
	calls := 0

	// Act
	err = r.Walk(func(archive.Entry, io.Reader) error {
		calls++
		return expect.ErrNotMet
	})

	// Assert
	require.ErrorIs(t, err, expect.ErrNotMet)
	assert.Equal(t, 1, calls)
}

// TestFormatWithArchiver checks the zip format end to end, through the engine.
func TestFormatWithArchiver(t *testing.T) {
	zeros := make([]byte, 1<<20)
	tests := []struct {
		name    string
		limits  config.Archive
		content func(t *testing.T) []byte
		entry   string
		want    string
		wantErr error
		wantMsg string
	}{
		{name: "a file entry", content: standard, entry: "README.md", want: "hello"},
		{name: "a directory entry", content: standard, entry: "bin/", wantErr: expect.ErrNotMet},
		{name: "an empty archive", content: func(t *testing.T) []byte { return zipOf(t) }, entry: "README.md", wantErr: expect.ErrNotMet},
		{name: "not a zip", content: func(*testing.T) []byte { return []byte("hello, world") }, entry: "README.md", wantMsg: "not a supported archive (zip)"},
		{name: "a zip behind a prefix", content: prefixed, entry: "bin/app", want: "binary"},
		{name: "a parent folder", content: func(t *testing.T) []byte {
			return zipOf(t, member{name: "README.md", body: "x"}, member{name: "../evil", body: "x"})
		}, entry: "README.md", wantMsg: `unsafe entry: "../evil" leaves its folder`},
		{name: "a symbolic link", content: func(t *testing.T) []byte {
			return zipOf(t, member{name: "README.md", body: "x"}, member{name: "link", body: "/etc/passwd", mode: fs.ModeSymlink | 0o777})
		}, entry: "README.md", wantMsg: `unsafe entry: "link" is a symbolic link`},
		{name: "a bomb over the limit", limits: config.Archive{MaxExtractedSize: 1 << 10}, content: func(t *testing.T) []byte {
			return zipOf(t, member{name: "bomb", body: string(zeros)})
		}, entry: "bomb", wantMsg: "extracts to more than archive.max_extracted_size"},
		{name: "a bomb declaring fewer bytes than it holds", limits: config.Archive{MaxExtractedSize: 1 << 10}, content: func(t *testing.T) []byte {
			return lyingZipOf(t, "bomb", zeros, 10)
		}, entry: "bomb", wantErr: zip.ErrFormat},
		{name: "a bomb declaring fewer bytes than it holds, without a limit", content: func(t *testing.T) []byte {
			return lyingZipOf(t, "bomb", zeros, 10)
		}, entry: "bomb", wantErr: zip.ErrFormat},
		// Not refused as too large: the integrity check fails on the bytes read.
		{name: "a declared size over the limit is not trusted", limits: config.Archive{MaxExtractedSize: 5}, content: func(t *testing.T) []byte {
			return lyingZipOf(t, "small", []byte("hello"), 1<<40)
		}, entry: "small", wantErr: io.ErrUnexpectedEOF},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a, path := archive.New(tc.limits, Format{}), writeFile(t, tc.content(t))

			// Act
			got, err := a.Read(t.Context(), path, tc.entry)

			// Assert
			switch {
			case tc.wantErr != nil:
				require.ErrorIs(t, err, tc.wantErr)
			case tc.wantMsg != "":
				require.ErrorContains(t, err, tc.wantMsg)
			default:
				require.NoError(t, err)
				assert.Equal(t, tc.want, string(got))
			}
		})
	}
}
