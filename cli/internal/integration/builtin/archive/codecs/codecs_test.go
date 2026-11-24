package codecs

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive"
)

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

type named struct{ codec }

func (named) EntryName(head []byte) string {
	line, _, _ := bytes.Cut(head, []byte("\n"))
	return string(bytes.TrimPrefix(line, []byte("CODEC ")))
}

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
		if err := fn(archive.Entry{Name: name}, strings.NewReader(body)); err != nil {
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

// opener opens content with f: as a file, whose name path gives the way the engine's
// *os.File does (none when empty), or as a stream.
type opener func(ctx context.Context, f Format, content []byte, budget *archive.Budget) (archive.Reader, error)

func asFile(path string) opener {
	return func(ctx context.Context, f Format, content []byte, budget *archive.Budget) (archive.Reader, error) {
		var r io.ReaderAt = bytes.NewReader(content)
		if path != "" {
			r = file{Reader: bytes.NewReader(content), path: path}
		}
		return f.Open(ctx, r, int64(len(content)), budget)
	}
}

func asStream(ctx context.Context, f Format, content []byte, budget *archive.Budget) (archive.Reader, error) {
	return f.OpenStream(ctx, bytes.NewReader(content), budget)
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
		// onEntry is called at each entry the walk reaches; before is called with the cancel
		// before the call.
		before  func(cancel context.CancelFunc)
		onEntry func(cancel context.CancelFunc)
	}{
		{name: "a ctx done before the call", before: func(cancel context.CancelFunc) { cancel() }, onEntry: func(context.CancelFunc) {}},
		{name: "a ctx done during the walk stops the skips of what is left", before: func(context.CancelFunc) {}, onEntry: func(cancel context.CancelFunc) { cancel() }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			tc.before(cancel)
			content, entries := stream("", unread), 0

			// Act
			r, err := New(codec{}, lines{magic: "LINES"}).Open(ctx, bytes.NewReader(content), int64(len(content)), nil)
			if err == nil {
				err = r.Walk(func(archive.Entry, io.Reader) error {
					entries++
					tc.onEntry(cancel)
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

type walked struct {
	entry   archive.Entry
	content string
}

func TestFormatOpen(t *testing.T) {
	inner := "LINES\nREADME.md=hello\nbin/app=binary\n"
	long := strings.Repeat("hello", 1000)
	tests := []struct {
		name        string
		codec       Codec
		inner       []archive.StreamFormat
		open        opener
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
				{entry: archive.Entry{Name: "README.md"}, content: "hello"},
				{entry: archive.Entry{Name: "bin/app"}, content: "binary"},
			},
		},
		{
			name: "an inner format read as a stream", codec: codec{}, open: asStream,
			inner: []archive.StreamFormat{lines{magic: "LINES"}}, content: stream("", inner),
			want: []walked{
				{entry: archive.Entry{Name: "README.md"}, content: "hello"},
				{entry: archive.Entry{Name: "bin/app"}, content: "binary"},
			},
		},
		{
			name: "one entry named by the stream when no inner format accepts", codec: named{}, open: asFile("/tmp/renamed.cd"),
			inner: []archive.StreamFormat{lines{magic: "OTHER"}}, content: stream("notes.txt", "hello"),
			want: []walked{{entry: archive.Entry{Name: "notes.txt"}, content: "hello"}},
		},
		{
			name: "one entry named by the file without the extension when the stream names none", codec: named{}, open: asFile("/tmp/notes.txt.cd"),
			content: stream("", "hello"),
			want:    []walked{{entry: archive.Entry{Name: "notes.txt"}, content: "hello"}},
		},
		{
			name: "one entry named by the file without the extension when the codec names none", codec: codec{}, open: asFile("/tmp/notes.txt.cd"),
			content: stream("ignored", "hello"),
			want:    []walked{{entry: archive.Entry{Name: "notes.txt"}, content: "hello"}},
		},
		{
			name: "one entry named content when the file does not end in the extension", codec: codec{}, open: asFile("/tmp/notes"),
			content: stream("", "hello"),
			want:    []walked{{entry: archive.Entry{Name: "content"}, content: "hello"}},
		},
		{
			name: "one entry named content when the file is only the extension", codec: codec{}, open: asFile("/tmp/.cd"),
			content: stream("", "hello"),
			want:    []walked{{entry: archive.Entry{Name: "content"}, content: "hello"}},
		},
		{
			name: "one entry named content when read as a stream", codec: codec{}, open: asStream,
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
			open := tc.open
			if open == nil {
				open = asFile("")
			}
			var got []walked

			// Act
			r, err := open(t.Context(), f, tc.content, nil)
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
			require.ErrorIs(t, err, tc.wantErr)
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
		open        opener
		content     string
		wantOpenMsg string
		wantWalkMsg string
	}{
		{name: "inner entries no one reads, over the limit", limit: 1 << 10, content: unread, wantWalkMsg: tooLarge},
		{name: "inner entries no one reads, over the limit, read as a stream", limit: 1 << 10, open: asStream, content: unread, wantWalkMsg: tooLarge},
		{name: "inner entries no one reads, within the limit", limit: int64(len(unread)), content: unread},
		{name: "one entry no one reads", limit: 1 << 10, content: zeros},
		{name: "a head over the limit", limit: 100, content: zeros, wantOpenMsg: tooLarge},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			f, content, budget := New(codec{}, lines{magic: "LINES"}), stream("", tc.content), archive.NewBudget(tc.limit)
			open := tc.open
			if open == nil {
				open = asFile("")
			}

			// Act
			r, err := open(t.Context(), f, content, budget)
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
	// Arrange
	s := &sticky{r: &eofOnce{data: "hello"}}
	var got bytes.Buffer

	// Act
	_, copyErr := io.Copy(&got, s)
	_, again := s.Read(make([]byte, 8))
	_, andAgain := s.Read(make([]byte, 8))

	// Assert
	require.NoError(t, copyErr)
	assert.Equal(t, "hello", got.String(), "io.EOF is kept, the reader under it is not read again")
	require.ErrorIs(t, again, io.EOF)
	require.ErrorIs(t, andAgain, io.EOF)
	_, writerTo := any(s).(io.WriterTo)
	assert.False(t, writerTo)
}

// TestFormatWithArchiver checks the composition end to end, through the engine, whose
// own rules archive_test.go tests.
func TestFormatWithArchiver(t *testing.T) {
	tests := []struct {
		name    string
		limits  config.Archive
		base    string
		content []byte
		entry   string
		want    string
		wantMsg string
	}{
		{name: "an entry of the inner format", base: "app.lines.cd", content: stream("", "LINES\nbin/app=binary\n"), entry: "bin/app", want: "binary"},
		{name: "one entry named by the stream", base: "renamed.cd", content: stream("notes.txt", "hello"), entry: "notes.txt", want: "hello"},
		{name: "one entry named by the file without the extension", base: "notes.txt.cd", content: stream("", "hello"), entry: "notes.txt", want: "hello"},
		{name: "one entry named content", base: "notes", content: stream("", "hello"), entry: "content", want: "hello"},
		// Read walks twice, each inflating the 21 bytes again, on one budget.
		{name: "both walks of Read within one budget", limits: config.Archive{MaxExtractedSize: 42}, base: "app.lines.cd",
			content: stream("", "LINES\nbin/app=binary\n"), entry: "bin/app", want: "binary"},
		{name: "both walks of Read over one budget", limits: config.Archive{MaxExtractedSize: 41}, base: "app.lines.cd",
			content: stream("", "LINES\nbin/app=binary\n"), entry: "bin/app", wantMsg: tooLarge},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a := archive.New(tc.limits, New(named{}, lines{magic: "LINES"}))
			path := writeFile(t, tc.base, tc.content)
			var got []byte

			// Act
			err := a.Read(t.Context(), path, tc.entry, func(r io.Reader) (err error) {
				got, err = io.ReadAll(r)
				return err
			})

			// Assert
			if tc.wantMsg != "" {
				require.ErrorContains(t, err, tc.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(got))
		})
	}
}
