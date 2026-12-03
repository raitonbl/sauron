package tar

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/archive"
)

func TestFormatDetect(t *testing.T) {
	valid := tarOf(t, member{name: "a.txt", body: "x"})
	other := bytes.Clone(valid)
	copy(other[magicOffset:], "xxxxx")
	v7 := v7Of(t, unsignedSum)
	badSum := bytes.Clone(v7)
	badSum[0] = 'b'
	// archive/tar also accepts the checksum summed as signed bytes.
	signed := v7Of(t, func(block []byte) int64 {
		var n int64
		for _, c := range block {
			n += int64(c)
			if c >= 0x80 {
				n -= 0x100
			}
		}
		return n
	})
	tests := []struct {
		name string
		head []byte
		want bool
	}{
		{name: "a ustar header", head: valid[:blockSize], want: true},
		{name: "ustar ends the head", head: valid[:magicOffset+len(magic)], want: true},
		{name: "a head cut inside the magic", head: valid[:magicOffset+4]},
		{name: "a v7 header with a valid checksum", head: v7[:blockSize], want: true},
		{name: "a v7 header with a signed checksum", head: signed[:blockSize], want: true},
		{name: "a v7 header with an invalid checksum", head: badSum[:blockSize]},
		{name: "a v7 header cut short", head: v7[:blockSize-1]},
		{name: "an all-zero first block, an empty tar", head: make([]byte, blockSize), want: true},
		{name: "a zero block cut short", head: make([]byte, blockSize-1)},
		{name: "another magic at the offset, so no valid checksum", head: other[:blockSize]},
		{name: "a block of text", head: bytes.Repeat([]byte("x"), blockSize)},
		{name: "a zip", head: []byte("PK\x03\x04 and more")},
		{name: "an empty head"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			f := Format{}

			// Act
			got := f.Detect(t.Context(), tc.head)

			// Assert
			assert.Equal(t, tc.want, got)
			assert.Equal(t, "tar", f.Name())
		})
	}
}

func asFile(ctx context.Context, data []byte) (archive.Reader, error) {
	return Format{}.Open(ctx, bytes.NewReader(data), int64(len(data)), nil)
}

func asStream(ctx context.Context, data []byte) (archive.Reader, error) {
	return Format{}.OpenStream(ctx, bytes.NewReader(data), nil)
}

func TestFormatOpen(t *testing.T) {
	tests := []struct {
		name    string
		content func(t *testing.T) []byte
		open    func(ctx context.Context, data []byte) (archive.Reader, error)
		want    []walked
	}{
		{name: "an empty tar", content: func(t *testing.T) []byte { return tarOf(t) }},
		{name: "an all-zero block", content: func(*testing.T) []byte { return make([]byte, blockSize) }},
		{
			name: "files and a folder in order",
			content: func(t *testing.T) []byte {
				return tarOf(t,
					member{name: "bin/", typeflag: tar.TypeDir, mode: 0o755},
					member{name: "bin/app", body: "hello", mode: 0o755},
					member{name: "readme", mode: 0o644},
				)
			},
			want: []walked{
				{entry: archive.Entry{Name: "bin/", Mode: fs.ModeDir | 0o755}},
				{entry: archive.Entry{Name: "bin/app", Mode: 0o755}, body: "hello"},
				{entry: archive.Entry{Name: "readme", Mode: 0o644}},
			},
		},
		{
			name: "the same name twice yields both",
			content: func(t *testing.T) []byte {
				return tarOf(t, member{name: "a", body: "one"}, member{name: "a", body: "three"})
			},
			want: []walked{
				{entry: archive.Entry{Name: "a"}, body: "one"},
				{entry: archive.Entry{Name: "a"}, body: "three"},
			},
		},
		{
			name: "a global header is metadata, so it counts toward max_entries",
			content: func(t *testing.T) []byte {
				return tarOf(t, member{name: "g", typeflag: tar.TypeXGlobalHeader}, member{name: "a", body: "x"})
			},
			want: []walked{
				{entry: archive.Entry{Name: "g", Mode: fs.ModeIrregular, Meta: true}},
				{entry: archive.Entry{Name: "a"}, body: "x"},
			},
		},
		{
			name: "links, for the engine to refuse",
			content: func(t *testing.T) []byte {
				return tarOf(t, member{name: "s", typeflag: tar.TypeSymlink, linkname: "a"}, member{name: "h", typeflag: tar.TypeLink, linkname: "a"})
			},
			want: []walked{
				{entry: archive.Entry{Name: "s", Mode: fs.ModeSymlink}},
				{entry: archive.Entry{Name: "h", Mode: fs.ModeIrregular}},
			},
		},
		{
			name:    "a v7 tar",
			content: func(t *testing.T) []byte { return v7Of(t, unsignedSum) },
			want:    []walked{{entry: archive.Entry{Name: "a.txt", Mode: 0o644}, body: "x"}},
		},
		{
			name:    "read as a stream",
			content: func(t *testing.T) []byte { return tarOf(t, member{name: "a", body: "x"}) },
			open:    asStream,
			want:    []walked{{entry: archive.Entry{Name: "a"}, body: "x"}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			data := tc.content(t)
			open := tc.open
			if open == nil {
				open = asFile
			}

			// Act
			r, err := open(t.Context(), data)
			require.NoError(t, err)
			got, err := walkAll(t, r)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			require.NoError(t, r.Close())
		})
	}
}

func TestMode(t *testing.T) {
	tests := []struct {
		name     string
		typeflag byte
		want     fs.FileMode
	}{
		{name: "a regular file", typeflag: tar.TypeReg, want: 0o640},
		{name: "a contiguous file", typeflag: tar.TypeCont, want: 0o640},
		{name: "a GNU sparse file is a regular file", typeflag: tar.TypeGNUSparse, want: 0o640},
		{name: "a folder", typeflag: tar.TypeDir, want: fs.ModeDir | 0o640},
		{name: "a symbolic link", typeflag: tar.TypeSymlink, want: fs.ModeSymlink | 0o640},
		{name: "a hard link has no word, so it is irregular", typeflag: tar.TypeLink, want: fs.ModeIrregular | 0o640},
		{name: "a character device", typeflag: tar.TypeChar, want: fs.ModeDevice | fs.ModeCharDevice | 0o640},
		{name: "a block device", typeflag: tar.TypeBlock, want: fs.ModeDevice | 0o640},
		{name: "a named pipe", typeflag: tar.TypeFifo, want: fs.ModeNamedPipe | 0o640},
		{name: "an unknown type", typeflag: 'Z', want: fs.ModeIrregular | 0o640},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			h := &tar.Header{Typeflag: tc.typeflag, Mode: 0o100640}

			// Act
			got := reader{}.mode(h)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestReaderWalk(t *testing.T) {
	valid := tarOf(t, member{name: "a", body: "hello"})
	tests := []struct {
		name    string
		data    []byte
		fn      func(archive.Entry, io.Reader) error
		wantErr error
	}{
		{name: "fn's error stops the walk", data: valid, fn: func(archive.Entry, io.Reader) error { return errBoom }, wantErr: errBoom},
		{name: "a corrupt header", data: bytes.Repeat([]byte("x"), blockSize), fn: func(archive.Entry, io.Reader) error { return nil }, wantErr: tar.ErrHeader},
		{name: "a truncated body", data: valid[:blockSize+2], fn: func(_ archive.Entry, c io.Reader) error {
			_, err := io.ReadAll(c)
			return err
		}, wantErr: io.ErrUnexpectedEOF},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			r, err := Format{}.Open(t.Context(), bytes.NewReader(tc.data), int64(len(tc.data)), nil)
			require.NoError(t, err)

			// Act
			err = r.Walk(tc.fn)

			// Assert
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}
