package gzip

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
)

var errBoom = errors.New("boom")

// lines is a StreamFormat whose archives are its magic and a newline, then one
// "name=body" line per entry.
type lines struct {
	magic   string
	openErr error
}

func (lines) Name() string { return "lines" }

func (l lines) Detect(head []byte) bool { return bytes.HasPrefix(head, []byte(l.magic+"\n")) }

func (lines) Open(io.ReaderAt, int64, int64) (archive.Reader, error) {
	return nil, errors.New("lines: only read as a stream")
}

func (l lines) OpenStream(r io.Reader) (archive.Reader, error) {
	if l.openErr != nil {
		return nil, l.openErr
	}
	return linesReader{bufio.NewScanner(r)}, nil
}

type linesReader struct{ s *bufio.Scanner }

func (r linesReader) Walk(fn func(archive.Entry, io.Reader) error) error {
	r.s.Scan()
	for r.s.Scan() {
		name, body, _ := strings.Cut(r.s.Text(), "=")
		if err := fn(archive.Entry{Name: name, Size: int64(len(body))}, strings.NewReader(body)); err != nil {
			return err
		}
	}
	return r.s.Err()
}

func (linesReader) Close() error { return nil }

func gzipOf(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	require.NoError(t, err)
	w.Name = name
	_, err = w.Write(content)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return buf.Bytes()
}

func writeFile(t *testing.T, base string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), base)
	require.NoError(t, os.WriteFile(path, content, 0o600))
	return path
}

func TestFormatDetect(t *testing.T) {
	tests := []struct {
		name string
		head []byte
		want bool
	}{
		{name: "the gzip magic", head: []byte("\x1f\x8b\x08rest"), want: true},
		{name: "another file", head: []byte("PK\x03\x04")},
		{name: "a head too short", head: []byte("\x1f")},
		{name: "no head", head: nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			f := New(lines{magic: "LINES"})

			// Act
			got := f.Detect(tc.head)

			// Assert
			assert.Equal(t, tc.want, got)
			assert.Equal(t, "gzip", f.Name())
		})
	}
}

// walked is what a walk saw of one entry.
type walked struct {
	entry   archive.Entry
	content string
}

func TestFormatOpen(t *testing.T) {
	inner := []byte("LINES\nREADME.md=hello\nbin/app=binary\n")
	tests := []struct {
		name        string
		inner       []archive.StreamFormat
		content     func(t *testing.T) []byte
		want        []walked
		wantOpenErr error
		wantReadErr error
	}{
		{name: "the first inner format that accepts walks the stream",
			inner:   []archive.StreamFormat{lines{magic: "OTHER"}, lines{magic: "LINES"}},
			content: func(t *testing.T) []byte { return gzipOf(t, "", inner) },
			want: []walked{
				{entry: archive.Entry{Name: "README.md", Size: 5}, content: "hello"},
				{entry: archive.Entry{Name: "bin/app", Size: 6}, content: "binary"},
			}},
		{name: "one entry named by the header when no inner format accepts",
			inner:   []archive.StreamFormat{lines{magic: "OTHER"}},
			content: func(t *testing.T) []byte { return gzipOf(t, "notes.txt", []byte("hello")) },
			want:    []walked{{entry: archive.Entry{Name: "notes.txt", Size: 5}, content: "hello"}}},
		{name: "one entry named content without a header name or a file name",
			content: func(t *testing.T) []byte { return gzipOf(t, "", []byte("hello")) },
			want:    []walked{{entry: archive.Entry{Name: "content", Size: 5}, content: "hello"}}},
		{name: "an empty stream",
			inner:   []archive.StreamFormat{lines{magic: "LINES"}},
			content: func(t *testing.T) []byte { return gzipOf(t, "", nil) },
			want:    []walked{{entry: archive.Entry{Name: "content"}}}},
		{name: "an inner format that cannot open the stream",
			inner:       []archive.StreamFormat{lines{magic: "LINES", openErr: errBoom}},
			content:     func(t *testing.T) []byte { return gzipOf(t, "", inner) },
			wantOpenErr: errBoom},
		{name: "not a gzip",
			content:     func(*testing.T) []byte { return []byte("hello, world") },
			wantOpenErr: gzip.ErrHeader},
		{name: "a truncated gzip",
			content: func(t *testing.T) []byte {
				b := gzipOf(t, "", bytes.Repeat([]byte("hello"), 1000))
				return b[:len(b)/2]
			},
			wantOpenErr: io.ErrUnexpectedEOF},
		{name: "a corrupt checksum within the head",
			content: func(t *testing.T) []byte {
				b := gzipOf(t, "", []byte("hello"))
				b[len(b)-8] ^= 0xff
				return b
			},
			wantOpenErr: gzip.ErrChecksum},
		{name: "a corrupt checksum past the head",
			content: func(t *testing.T) []byte {
				b := gzipOf(t, "", bytes.Repeat([]byte("hello"), 1000))
				b[len(b)-8] ^= 0xff
				return b
			},
			wantReadErr: gzip.ErrChecksum},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			content := tc.content(t)
			var got []walked

			// Act
			r, err := New(tc.inner...).Open(bytes.NewReader(content), int64(len(content)), 0)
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
	content := gzipOf(t, "", []byte("hello"))
	r, err := New().Open(bytes.NewReader(content), int64(len(content)), 0)
	require.NoError(t, err)

	// Act
	err = r.Walk(func(archive.Entry, io.Reader) error { return expect.ErrNotMet })

	// Assert
	require.ErrorIs(t, err, expect.ErrNotMet)
	require.NoError(t, r.Close())
}

// TestFormatOpenLimit checks the limit bounds what a walk inflates, whether or not its
// entries are read.
func TestFormatOpenLimit(t *testing.T) {
	unread := []byte("LINES\n" + strings.Repeat("a="+strings.Repeat("0", 100)+"\n", 100))
	zeros := make([]byte, 1<<20)
	tests := []struct {
		name        string
		limit       int64
		content     []byte
		wantOpenMsg string
		wantWalkMsg string
	}{
		{name: "inner entries no one reads, over the limit", limit: 1 << 10, content: unread,
			wantWalkMsg: "extracts to more than archive.max_extracted_size"},
		{name: "inner entries no one reads, within the limit", limit: int64(len(unread)), content: unread},
		{name: "a plain gzip whose entry no one reads", limit: 1 << 10, content: zeros},
		{name: "a head over the limit", limit: 100, content: zeros,
			wantOpenMsg: "extracts to more than archive.max_extracted_size"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			content := gzipOf(t, "", tc.content)

			// Act
			r, err := New(lines{magic: "LINES"}).Open(bytes.NewReader(content), int64(len(content)), tc.limit)
			if tc.wantOpenMsg != "" {
				require.ErrorContains(t, err, tc.wantOpenMsg)
				return
			}
			require.NoError(t, err)
			err = r.Walk(func(archive.Entry, io.Reader) error { return nil })

			// Assert
			require.NoError(t, r.Close())
			if tc.wantWalkMsg != "" {
				require.ErrorContains(t, err, tc.wantWalkMsg)
				return
			}
			require.NoError(t, err)
		})
	}
}

// TestFormatWithArchiver checks the gzip format end to end, through the engine.
func TestFormatWithArchiver(t *testing.T) {
	zeros := make([]byte, 1<<20)
	tests := []struct {
		name    string
		limits  config.Archive
		base    string
		content func(t *testing.T) []byte
		entry   string
		want    string
		wantErr error
		wantMsg string
	}{
		{name: "an entry of the inner format", base: "app.lines.gz", entry: "bin/app", want: "binary",
			content: func(t *testing.T) []byte { return gzipOf(t, "", []byte("LINES\nbin/app=binary\n")) }},
		{name: "a plain .gz named by its header", base: "renamed.gz", entry: "notes.txt", want: "hello",
			content: func(t *testing.T) []byte { return gzipOf(t, "notes.txt", []byte("hello")) }},
		{name: "a plain .gz named by its base name without .gz", base: "notes.txt.gz", entry: "notes.txt", want: "hello",
			content: func(t *testing.T) []byte { return gzipOf(t, "", []byte("hello")) }},
		{name: "a plain gzip named content without .gz", base: "notes", entry: "content", want: "hello",
			content: func(t *testing.T) []byte { return gzipOf(t, "", []byte("hello")) }},
		{name: "a header name that leaves its folder", base: "evil.gz", entry: "evil",
			content: func(t *testing.T) []byte { return gzipOf(t, "../evil", []byte("x")) },
			wantMsg: `unsafe entry: "../evil" leaves its folder`},
		{name: "a gzip bomb", limits: config.Archive{MaxExtractedSize: 1 << 10}, base: "bomb.gz", entry: "bomb",
			content: func(t *testing.T) []byte { return gzipOf(t, "", zeros) },
			wantMsg: "extracts to more than archive.max_extracted_size"},
		{name: "a gzip bomb in the inner format", limits: config.Archive{MaxExtractedSize: 1 << 10}, base: "bomb.lines.gz", entry: "bomb",
			content: func(t *testing.T) []byte {
				return gzipOf(t, "", []byte("LINES\nbomb="+strings.Repeat("0", 32<<10)+"\n"))
			},
			wantMsg: "extracts to more than archive.max_extracted_size"},
		{name: "an absent entry", base: "notes.txt.gz", entry: "other",
			content: func(t *testing.T) []byte { return gzipOf(t, "", []byte("hello")) },
			wantErr: expect.ErrNotMet},
		{name: "not a gzip", base: "notes.txt.gz", entry: "notes.txt",
			content: func(*testing.T) []byte { return []byte("hello, world") },
			wantMsg: "not a supported archive (gzip)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a := archive.New(tc.limits, New(lines{magic: "LINES"}))
			path := writeFile(t, tc.base, tc.content(t))

			// Act
			got, err := a.Read(path, tc.entry)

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
