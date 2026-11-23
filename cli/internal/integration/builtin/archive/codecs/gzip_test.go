package codecs

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive"
	archivetar "github.com/delfimarime/sauron/cli/internal/integration/builtin/archive/tar"
)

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

// tarOf is a tar of one file.
func tarOf(t *testing.T, name, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	require.NoError(t, w.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Typeflag: tar.TypeReg, Size: int64(len(body))}))
	_, err := w.Write([]byte(body))
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return buf.Bytes()
}

func TestGzipDetect(t *testing.T) {
	tests := []struct {
		name string
		head []byte
		want bool
	}{
		{name: "the gzip magic", head: []byte("\x1f\x8b\x08rest"), want: true},
		{name: "another file", head: []byte("PK\x03\x04")},
		{name: "a head too short", head: []byte("\x1f")},
		{name: "no head"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			c := Gzip{}

			// Act
			got := c.Detect(t.Context(), tc.head)

			// Assert
			assert.Equal(t, tc.want, got)
			assert.Equal(t, "gz", c.Name())
			assert.Equal(t, ".gz", c.Extension())
		})
	}
}

func TestGzipNewReader(t *testing.T) {
	tests := []struct {
		name    string
		content func(t *testing.T) []byte
		want    string
		wantErr error
	}{
		{name: "a gzip", content: func(t *testing.T) []byte { return gzipOf(t, "", []byte("hello")) }, want: "hello"},
		{name: "several members", content: func(t *testing.T) []byte {
			return append(gzipOf(t, "", []byte("hello, ")), gzipOf(t, "", []byte("world"))...)
		}, want: "hello, world"},
		{name: "not a gzip", content: func(*testing.T) []byte { return []byte("hello, world") }, wantErr: gzip.ErrHeader},
		{name: "a truncated gzip", content: func(t *testing.T) []byte {
			b := gzipOf(t, "", bytes.Repeat([]byte("hello"), 1000))
			return b[:len(b)/2]
		}, wantErr: io.ErrUnexpectedEOF},
		{name: "a corrupt checksum", content: func(t *testing.T) []byte {
			b := gzipOf(t, "", []byte("hello"))
			b[len(b)-8] ^= 0xff
			return b
		}, wantErr: gzip.ErrChecksum},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			content := tc.content(t)

			var got []byte

			// Act
			rc, err := Gzip{}.NewReader(bytes.NewReader(content))
			if err == nil {
				got, err = io.ReadAll(rc)
				_ = rc.Close()
			}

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

func TestGzipEntryName(t *testing.T) {
	tests := []struct {
		name string
		head func(t *testing.T) []byte
		want string
	}{
		{name: "the header's name", head: func(t *testing.T) []byte { return gzipOf(t, "notes.txt", []byte("hello")) }, want: "notes.txt"},
		{name: "a header without a name", head: func(t *testing.T) []byte { return gzipOf(t, "", []byte("hello")) }},
		{name: "a name longer than the head", head: func(t *testing.T) []byte {
			return gzipOf(t, strings.Repeat("a", archive.HeadSize), []byte("hello"))[:archive.HeadSize]
		}},
		{name: "not a gzip", head: func(*testing.T) []byte { return []byte("hello, world") }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			head := tc.head(t)

			// Act
			got := Gzip{}.EntryName(head)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

// TestCodecWithTar checks a tar.gz round trip through the composition; what the
// composition holds once for every codec is compressed's to test.
func TestGzipWithTar(t *testing.T) {
	tests := []struct {
		name    string
		content []byte
		want    []string
	}{
		{name: "a tar.gz", content: gzipOf(t, "", tarOf(t, "bin/app", "binary")), want: []string{"bin/app=binary"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			f := New(Gzip{}, archivetar.Format{})
			var got []string

			// Act
			r, err := f.OpenStream(t.Context(), bytes.NewReader(tc.content), nil)
			require.NoError(t, err)
			err = r.Walk(func(e archive.Entry, content io.Reader) error {
				b, err := io.ReadAll(content)
				got = append(got, e.Name+"="+string(b))
				return err
			})

			// Assert
			require.NoError(t, err)
			require.NoError(t, r.Close())
			assert.Equal(t, tc.want, got)
		})
	}
}
