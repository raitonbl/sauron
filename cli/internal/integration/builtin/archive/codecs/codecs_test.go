package codecs

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
)

var errBoom = errors.New("boom")

const tooLarge = "extracts to more than archive.max_extracted_size"

// codec is a Codec whose streams are a "CODEC <name>\n" line, then the content as it is.
type codec struct {
	openErr error
	// failAfter, when positive, fails the stream with errBoom after that many bytes.
	failAfter int
	// closes counts the decompressor's closes, when set.
	closes *int
}

func (codec) Name() string { return "codec" }

func (codec) Extension() string { return ".cd" }

func (codec) Detect(_ context.Context, head []byte) bool {
	return bytes.HasPrefix(head, []byte("CODEC "))
}

func (c codec) NewReader(r io.Reader) (io.ReadCloser, error) {
	if c.openErr != nil {
		return nil, c.openErr
	}
	br := bufio.NewReader(r)
	if _, err := br.ReadString('\n'); err != nil {
		return nil, err
	}
	var content io.Reader = br
	if c.failAfter > 0 {
		content = io.MultiReader(io.LimitReader(br, int64(c.failAfter)), iotest.ErrReader(errBoom))
	}
	return decompressor{r: content, closes: c.closes}, nil
}

// named is a codec that is also a Namer.
type named struct{ codec }

func (named) EntryName(head []byte) string {
	line, _, _ := bytes.Cut(head, []byte("\n"))
	return string(bytes.TrimPrefix(line, []byte("CODEC ")))
}

// detecting is a codec that is also a FileDetector.
type detecting struct {
	codec
	accept bool
	// asked records the call, when set.
	asked *bool
}

func (d detecting) DetectFile(_ context.Context, file io.Reader) bool {
	if d.asked != nil {
		*d.asked = true
	}
	b, _ := io.ReadAll(file)
	return d.accept && len(b) > 0
}

type decompressor struct {
	r      io.Reader
	closes *int
}

func (d decompressor) Read(p []byte) (int, error) { return d.r.Read(p) }

func (d decompressor) Close() error {
	if d.closes != nil {
		*d.closes++
	}
	return nil
}

// lines is a StreamFormat whose archives are its magic and a newline, then one
// "name=body" line per entry.
type lines struct {
	magic   string
	openErr error
}

func (lines) Name() string { return "lines" }

func (l lines) Detect(_ context.Context, head []byte) bool {
	return bytes.HasPrefix(head, []byte(l.magic+"\n"))
}

func (lines) Open(context.Context, io.ReaderAt, int64, *archive.Budget) (archive.Reader, error) {
	return nil, errors.New("lines: only read as a stream")
}

func (l lines) OpenStream(_ context.Context, r io.Reader, _ *archive.Budget) (archive.Reader, error) {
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

// stream is content compressed with codec, recording name.
func stream(name, content string) []byte {
	return []byte("CODEC " + name + "\n" + content)
}

// file is a reader of content named path, as the engine's *os.File is.
type file struct {
	*bytes.Reader
	path string
}

func (f file) Name() string { return f.path }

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
		{name: "the codec's stream", head: stream("", "x"), want: true},
		{name: "another file", head: []byte("PK\x03\x04")},
		{name: "no head"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			f := New(codec{}, lines{magic: "LINES"})

			// Act
			got := f.Detect(t.Context(), tc.head)

			// Assert
			assert.Equal(t, tc.want, got)
			assert.Equal(t, "codec", f.Name())
		})
	}
}

func TestFormatDetectFile(t *testing.T) {
	content := stream("", "hello")
	tests := []struct {
		name      string
		codec     Codec
		path      string
		want      bool
		wantAsked bool
	}{
		{name: "a file named with the extension, accepted", codec: detecting{accept: true}, path: "/tmp/notes.cd", want: true, wantAsked: true},
		{name: "the extension in capitals", codec: detecting{accept: true}, path: "/tmp/NOTES.CD", want: true, wantAsked: true},
		{name: "a file named with the extension, refused", codec: detecting{}, path: "/tmp/notes.cd", wantAsked: true},
		{name: "a file named otherwise is not asked", codec: detecting{accept: true}, path: "/tmp/notes.bin"},
		{name: "a reader without a name is not asked", codec: detecting{accept: true}},
		{name: "a codec that is not a FileDetector", codec: codec{}, path: "/tmp/notes.cd"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			asked := false
			if d, ok := tc.codec.(detecting); ok {
				d.asked = &asked
				tc.codec = d
			}
			var r io.ReaderAt = bytes.NewReader(content)
			if tc.path != "" {
				r = file{Reader: bytes.NewReader(content), path: tc.path}
			}

			// Act
			got := New(tc.codec).DetectFile(t.Context(), r, int64(len(content)))

			// Assert
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.wantAsked, asked)
		})
	}
}

// TestFormatContext checks a done ctx stops what the composition inflates, the inner
// format's skips of entries no one reads included.
func TestFormatContext(t *testing.T) {
	// unread is over every buffer between the decompressor and the inner format.
	unread := "LINES\n" + strings.Repeat("a="+strings.Repeat("0", 100)+"\n", 1000)
	tests := []struct {
		name string
		// cancelled cancels the ctx before the call, else the first entry cancels it.
		cancelled bool
	}{
		{name: "a ctx done before the call", cancelled: true},
		{name: "a ctx done during the walk stops the skips of what is left"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.cancelled {
				cancel()
			}
			content, entries := stream("", unread), 0

			// Act
			r, err := New(codec{}, lines{magic: "LINES"}).Open(ctx, bytes.NewReader(content), int64(len(content)), nil)
			if err == nil {
				err = r.Walk(func(archive.Entry, io.Reader) error {
					entries++
					cancel()
					return nil
				})
				require.NoError(t, r.Close())
			}

			// Assert
			require.ErrorIs(t, err, context.Canceled)
			assert.Less(t, entries, 1000)
		})
	}
}

// walked is what a walk saw of one entry.
type walked struct {
	entry   archive.Entry
	content string
}

func TestFormatOpen(t *testing.T) {
	inner := "LINES\nREADME.md=hello\nbin/app=binary\n"
	long := strings.Repeat("hello", 1000)
	tests := []struct {
		name  string
		codec Codec
		inner []archive.StreamFormat
		// path names the file read, as the engine's is; none when empty.
		path        string
		stream      bool
		content     []byte
		want        []walked
		wantOpenErr error
		wantReadErr error
	}{
		{
			name: "the first inner format that accepts walks the stream", codec: codec{},
			inner:   []archive.StreamFormat{lines{magic: "OTHER"}, lines{magic: "LINES"}},
			content: stream("", inner),
			want: []walked{
				{entry: archive.Entry{Name: "README.md", Size: 5}, content: "hello"},
				{entry: archive.Entry{Name: "bin/app", Size: 6}, content: "binary"},
			},
		},
		{
			name: "an inner format read as a stream", codec: codec{}, stream: true,
			inner: []archive.StreamFormat{lines{magic: "LINES"}}, content: stream("", inner),
			want: []walked{
				{entry: archive.Entry{Name: "README.md", Size: 5}, content: "hello"},
				{entry: archive.Entry{Name: "bin/app", Size: 6}, content: "binary"},
			},
		},
		{
			name: "one entry named by the stream when no inner format accepts", codec: named{}, path: "/tmp/renamed.cd",
			inner: []archive.StreamFormat{lines{magic: "OTHER"}}, content: stream("notes.txt", "hello"),
			want: []walked{{entry: archive.Entry{Name: "notes.txt"}, content: "hello"}},
		},
		{
			name: "one entry named by the file without the extension when the stream names none", codec: named{}, path: "/tmp/notes.txt.cd",
			content: stream("", "hello"),
			want:    []walked{{entry: archive.Entry{Name: "notes.txt"}, content: "hello"}},
		},
		{
			name: "one entry named by the file without the extension when the codec names none", codec: codec{}, path: "/tmp/notes.txt.cd",
			content: stream("ignored", "hello"),
			want:    []walked{{entry: archive.Entry{Name: "notes.txt"}, content: "hello"}},
		},
		{
			name: "one entry named content when the file does not end in the extension", codec: codec{}, path: "/tmp/notes",
			content: stream("", "hello"),
			want:    []walked{{entry: archive.Entry{Name: "content"}, content: "hello"}},
		},
		{
			name: "one entry named content when the file is only the extension", codec: codec{}, path: "/tmp/.cd",
			content: stream("", "hello"),
			want:    []walked{{entry: archive.Entry{Name: "content"}, content: "hello"}},
		},
		{
			name: "one entry named content when read as a stream", codec: codec{}, stream: true,
			content: stream("", "hello"),
			want:    []walked{{entry: archive.Entry{Name: "content"}, content: "hello"}},
		},
		{
			name: "an empty stream", codec: codec{}, inner: []archive.StreamFormat{lines{magic: "LINES"}},
			content: stream("", ""),
			want:    []walked{{entry: archive.Entry{Name: "content"}}},
		},
		{
			name: "an inner format that cannot open the stream", codec: codec{},
			inner:       []archive.StreamFormat{lines{magic: "LINES", openErr: errBoom}},
			content:     stream("", inner),
			wantOpenErr: errBoom,
		},
		{name: "a codec that cannot open the stream", codec: codec{openErr: errBoom}, content: stream("", "hello"), wantOpenErr: errBoom},
		{name: "a stream that fails within the head", codec: codec{failAfter: 10}, content: stream("", long), wantOpenErr: errBoom},
		{name: "a stream that fails past the head", codec: codec{failAfter: 1000}, content: stream("", long), wantReadErr: errBoom},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			f := New(tc.codec, tc.inner...)
			var got []walked
			var r archive.Reader
			var err error

			// Act
			if tc.stream {
				r, err = f.OpenStream(t.Context(), bytes.NewReader(tc.content), nil)
			} else {
				var ra io.ReaderAt = bytes.NewReader(tc.content)
				if tc.path != "" {
					ra = file{Reader: bytes.NewReader(tc.content), path: tc.path}
				}
				r, err = f.Open(t.Context(), ra, int64(len(tc.content)), nil)
			}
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

// TestFormatClose checks the decompressor is closed once, whatever the stream holds.
func TestFormatClose(t *testing.T) {
	tests := []struct {
		name    string
		inner   lines
		content []byte
		wantErr error
	}{
		{name: "an inner format's reader closes it", inner: lines{magic: "LINES"}, content: stream("", "LINES\na=x\n")},
		{name: "one entry closes it", inner: lines{magic: "LINES"}, content: stream("", "hello")},
		{name: "an inner format failing to open closes it", inner: lines{magic: "LINES", openErr: errBoom}, content: stream("", "LINES\n"), wantErr: errBoom},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			closes := 0
			f := New(codec{closes: &closes}, tc.inner)

			// Act
			r, err := f.Open(t.Context(), bytes.NewReader(tc.content), int64(len(tc.content)), nil)
			if err == nil {
				err = r.Close()
			}

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, 1, closes)
		})
	}
}

// TestFormatBudget checks the budget bounds what a walk inflates, whether or not its
// entries are read, opened as a file or as a stream.
func TestFormatBudget(t *testing.T) {
	unread := "LINES\n" + strings.Repeat("a="+strings.Repeat("0", 100)+"\n", 100)
	zeros := string(make([]byte, 1<<20))
	tests := []struct {
		name        string
		limit       int64
		stream      bool
		content     string
		wantOpenMsg string
		wantWalkMsg string
	}{
		{name: "inner entries no one reads, over the limit", limit: 1 << 10, content: unread, wantWalkMsg: tooLarge},
		{name: "inner entries no one reads, over the limit, read as a stream", limit: 1 << 10, stream: true, content: unread, wantWalkMsg: tooLarge},
		{name: "inner entries no one reads, within the limit", limit: int64(len(unread)), content: unread},
		{name: "one entry no one reads", limit: 1 << 10, content: zeros},
		{name: "a head over the limit", limit: 100, content: zeros, wantOpenMsg: tooLarge},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			f, content, budget := New(codec{}, lines{magic: "LINES"}), stream("", tc.content), archive.NewBudget(tc.limit)
			var r archive.Reader
			var err error

			// Act
			if tc.stream {
				r, err = f.OpenStream(t.Context(), bytes.NewReader(content), budget)
			} else {
				r, err = f.Open(t.Context(), bytes.NewReader(content), int64(len(content)), budget)
			}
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

// eofOnce is a reader that ends with io.EOF, then fails if read again, as an lz4 stream
// does.
type eofOnce struct {
	data  string
	ended bool
}

func (e *eofOnce) Read(p []byte) (int, error) {
	if e.ended {
		return 0, errBoom
	}
	e.ended = true
	return copy(p, e.data), io.EOF
}

func (*eofOnce) WriteTo(io.Writer) (int64, error) { return 0, errBoom }

func TestSticky(t *testing.T) {
	tests := []struct {
		name  string
		reads int
	}{
		{name: "io.EOF is kept, the reader under it is not read again", reads: 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			s := &sticky{r: &eofOnce{data: "hello"}}
			var got bytes.Buffer
			var errs []error

			// Act
			_, copyErr := io.Copy(&got, s)
			for range tc.reads {
				_, err := s.Read(make([]byte, 8))
				errs = append(errs, err)
			}

			// Assert
			require.NoError(t, copyErr)
			assert.Equal(t, "hello", got.String())
			for _, err := range errs {
				require.ErrorIs(t, err, io.EOF)
			}
			_, writerTo := any(s).(io.WriterTo)
			assert.False(t, writerTo)
		})
	}
}

// TestFormatWithArchiver checks the composition end to end, through the engine.
func TestFormatWithArchiver(t *testing.T) {
	tests := []struct {
		name    string
		limits  config.Archive
		base    string
		content []byte
		entry   string
		want    string
		wantErr error
		wantMsg string
	}{
		{name: "an entry of the inner format", base: "app.lines.cd", content: stream("", "LINES\nbin/app=binary\n"), entry: "bin/app", want: "binary"},
		{name: "one entry named by the stream", base: "renamed.cd", content: stream("notes.txt", "hello"), entry: "notes.txt", want: "hello"},
		{name: "one entry named by the file without the extension", base: "notes.txt.cd", content: stream("", "hello"), entry: "notes.txt", want: "hello"},
		{name: "one entry named content", base: "notes", content: stream("", "hello"), entry: "content", want: "hello"},
		{name: "a recorded name that leaves its folder", base: "evil.cd", content: stream("../evil", "x"), entry: "evil",
			wantMsg: `unsafe entry: "../evil" leaves its folder`},
		{name: "a bomb", limits: config.Archive{MaxExtractedSize: 1 << 10}, base: "bomb.cd", content: stream("", string(make([]byte, 1<<20))), entry: "bomb",
			wantMsg: tooLarge},
		{name: "a bomb in the inner format", limits: config.Archive{MaxExtractedSize: 1 << 10}, base: "bomb.lines.cd",
			content: stream("", "LINES\nbomb="+strings.Repeat("0", 32<<10)+"\n"), entry: "bomb", wantMsg: tooLarge},
		// Read walks twice, each inflating the 21 bytes again, on one budget.
		{name: "both walks of Read within one budget", limits: config.Archive{MaxExtractedSize: 42}, base: "app.lines.cd",
			content: stream("", "LINES\nbin/app=binary\n"), entry: "bin/app", want: "binary"},
		{name: "both walks of Read over one budget", limits: config.Archive{MaxExtractedSize: 41}, base: "app.lines.cd",
			content: stream("", "LINES\nbin/app=binary\n"), entry: "bin/app", wantMsg: tooLarge},
		{name: "an absent entry", base: "notes.txt.cd", content: stream("", "hello"), entry: "other", wantErr: expect.ErrNotMet},
		{name: "not the codec's", base: "notes.txt.cd", content: []byte("hello, world"), entry: "notes.txt", wantMsg: "not a supported archive (codec)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a := archive.New(tc.limits, New(named{}, lines{magic: "LINES"}))
			path := writeFile(t, tc.base, tc.content)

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
