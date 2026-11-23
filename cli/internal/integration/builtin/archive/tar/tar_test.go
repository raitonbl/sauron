package tar

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive"
)

// member is one entry of a tar a test builds; a zero type is a regular file.
type member struct {
	name     string
	body     string
	typeflag byte
	linkname string
	mode     int64
}

func tarOf(t *testing.T, members ...member) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, m := range members {
		h := &tar.Header{Name: m.name, Typeflag: m.typeflag, Linkname: m.linkname, Mode: m.mode}
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
		}
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(m.body))
		}
		require.NoError(t, w.WriteHeader(h))
		if h.Typeflag == tar.TypeReg {
			_, err := w.Write([]byte(m.body))
			require.NoError(t, err)
		}
	}
	require.NoError(t, w.Close())
	return buf.Bytes()
}

type walked struct {
	entry archive.Entry
	body  string
}

func walkAll(t *testing.T, r archive.Reader) ([]walked, error) {
	t.Helper()
	var got []walked
	err := r.Walk(func(e archive.Entry, content io.Reader) error {
		b, err := io.ReadAll(content)
		require.NoError(t, err)
		got = append(got, walked{entry: e, body: string(b)})
		return nil
	})
	return got, err
}

func TestFormat_Name(t *testing.T) {
	assert.Equal(t, "tar", Format{}.Name())
}

func TestFormat_Detect(t *testing.T) {
	valid := tarOf(t, member{name: "a.txt", body: "x"})
	short := valid[:261]
	other := bytes.Clone(valid)
	copy(other[257:], "xxxxx")

	tests := []struct {
		name string
		head []byte
		want bool
	}{
		{name: "a tar's first block", head: valid[:512], want: true},
		{name: "ustar ends the head", head: valid[:262], want: true},
		{name: "a head cut inside the magic", head: short, want: false},
		{name: "another magic at the offset", head: other[:512], want: false},
		{name: "a zip", head: []byte("PK\x03\x04 and more"), want: false},
		{name: "an empty head", head: nil, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Format{}.Detect(tt.head)

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFormat_Open(t *testing.T) {
	tests := []struct {
		name    string
		members []member
		want    []walked
	}{
		{name: "an empty tar"},
		{
			name: "files and a folder in order",
			members: []member{
				{name: "bin/", typeflag: tar.TypeDir, mode: 0o755},
				{name: "bin/app", body: "hello", mode: 0o755},
				{name: "readme", body: "", mode: 0o644},
			},
			want: []walked{
				{entry: archive.Entry{Name: "bin/", Mode: fs.ModeDir | 0o755}},
				{entry: archive.Entry{Name: "bin/app", Mode: 0o755, Size: 5}, body: "hello"},
				{entry: archive.Entry{Name: "readme", Mode: 0o644}},
			},
		},
		{
			name:    "the same name twice yields both",
			members: []member{{name: "a", body: "one"}, {name: "a", body: "three"}},
			want: []walked{
				{entry: archive.Entry{Name: "a", Size: 3}, body: "one"},
				{entry: archive.Entry{Name: "a", Size: 5}, body: "three"},
			},
		},
		{
			name:    "a global header is metadata, so it counts toward max_entries",
			members: []member{{name: "g", typeflag: tar.TypeXGlobalHeader}, {name: "a", body: "x"}},
			want: []walked{
				{entry: archive.Entry{Name: "g", Mode: fs.ModeIrregular, Meta: true}},
				{entry: archive.Entry{Name: "a", Size: 1}, body: "x"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := tarOf(t, tt.members...)
			r, err := Format{}.Open(bytes.NewReader(data), int64(len(data)), 0)
			require.NoError(t, err)
			defer func() { require.NoError(t, r.Close()) }()

			got, err := walkAll(t, r)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFormat_OpenStream(t *testing.T) {
	data := tarOf(t, member{name: "a", body: "x"})

	r, err := Format{}.OpenStream(bytes.NewReader(data))
	require.NoError(t, err)
	got, err := walkAll(t, r)

	require.NoError(t, err)
	assert.Equal(t, []walked{{entry: archive.Entry{Name: "a", Size: 1}, body: "x"}}, got)
}

func TestReader_Walk_types(t *testing.T) {
	tests := []struct {
		name   string
		member member
		check  func(t *testing.T, mode fs.FileMode)
	}{
		{name: "regular", member: member{name: "a", body: "x"}, check: func(t *testing.T, m fs.FileMode) { assert.True(t, m.IsRegular()) }},
		{name: "folder", member: member{name: "d/", typeflag: tar.TypeDir}, check: func(t *testing.T, m fs.FileMode) { assert.True(t, m.IsDir()) }},
		{name: "symlink", member: member{name: "l", typeflag: tar.TypeSymlink, linkname: "a"}, check: func(t *testing.T, m fs.FileMode) { assert.NotZero(t, m&fs.ModeSymlink) }},
		{name: "hard link", member: member{name: "h", typeflag: tar.TypeLink, linkname: "a"}, check: func(t *testing.T, m fs.FileMode) {
			assert.NotZero(t, m&fs.ModeIrregular)
			assert.False(t, m.IsRegular())
		}},
		{name: "character device", member: member{name: "c", typeflag: tar.TypeChar}, check: func(t *testing.T, m fs.FileMode) {
			assert.NotZero(t, m&fs.ModeDevice)
			assert.NotZero(t, m&fs.ModeCharDevice)
		}},
		{name: "block device", member: member{name: "b", typeflag: tar.TypeBlock}, check: func(t *testing.T, m fs.FileMode) {
			assert.NotZero(t, m&fs.ModeDevice)
			assert.Zero(t, m&fs.ModeCharDevice)
		}},
		{name: "fifo", member: member{name: "f", typeflag: tar.TypeFifo}, check: func(t *testing.T, m fs.FileMode) { assert.NotZero(t, m&fs.ModeNamedPipe) }},
		{name: "an unknown type", member: member{name: "u", typeflag: 'Z'}, check: func(t *testing.T, m fs.FileMode) {
			assert.NotZero(t, m&fs.ModeIrregular)
			assert.False(t, m.IsRegular())
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := tarOf(t, tt.member)
			r, err := Format{}.OpenStream(bytes.NewReader(data))
			require.NoError(t, err)

			got, err := walkAll(t, r)

			require.NoError(t, err)
			require.Len(t, got, 1)
			tt.check(t, got[0].entry.Mode)
		})
	}
}

func TestReader_Walk_errors(t *testing.T) {
	boom := errors.New("boom")
	valid := tarOf(t, member{name: "a", body: "hello"})

	tests := []struct {
		name string
		data []byte
		fn   func(archive.Entry, io.Reader) error
		is   error
	}{
		{name: "fn's error stops the walk", data: valid, fn: func(archive.Entry, io.Reader) error { return boom }, is: boom},
		{name: "a corrupt header", data: bytes.Repeat([]byte("x"), 512), fn: func(archive.Entry, io.Reader) error { return nil }},
		{name: "a truncated body", data: valid[:512+2], fn: func(_ archive.Entry, c io.Reader) error {
			_, err := io.ReadAll(c)
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := Format{}.Open(bytes.NewReader(tt.data), int64(len(tt.data)), 0)
			require.NoError(t, err)

			err = r.Walk(tt.fn)

			require.Error(t, err)
			if tt.is != nil {
				assert.ErrorIs(t, err, tt.is)
			}
		})
	}
}
