package codecs

import (
	"bytes"
	"io"
	"math/rand/v2"
	"testing"

	"github.com/klauspost/compress/zstd"
	mholt "github.com/mholt/archives"
	fastxz "github.com/mikelolasagasti/xz"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	xzwriter "github.com/ulikunitz/xz"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive"
	archivetar "github.com/delfimarime/sauron/cli/internal/integration/builtin/archive/tar"
)

const unsupported = "not a supported archive"

// names are the codecs' names, in the order Codecs gives them.
var names = []string{"zst", "xz", "bz2", "lz4", "sz", "mz", "br"}

// writer is the compressor of the codec named name, with zstd's window and xz's
// dictionary at their encoders' defaults.
func writer(t *testing.T, name string, w io.Writer) io.WriteCloser {
	t.Helper()
	var wc io.WriteCloser
	var err error
	switch name {
	case "zst":
		wc, err = zstd.NewWriter(w)
	case "xz":
		wc, err = xzwriter.NewWriter(w)
	case "bz2":
		wc, err = mholt.Bz2{}.OpenWriter(w)
	case "lz4":
		wc, err = mholt.Lz4{}.OpenWriter(w)
	case "sz":
		wc, err = mholt.Sz{}.OpenWriter(w)
	case "mz":
		wc, err = mholt.MinLZ{}.OpenWriter(w)
	case "br":
		wc, err = mholt.Brotli{}.OpenWriter(w)
	}
	require.NoError(t, err)
	require.NotNil(t, wc, name)
	return wc
}

func compress(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	w := writer(t, name, &b)
	_, err := w.Write(content)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return b.Bytes()
}

func codecNamed(t *testing.T, name string) Codec {
	t.Helper()
	for _, c := range Library() {
		if c.Name() == name {
			return c
		}
	}
	require.Failf(t, "no codec", "%s", name)
	return nil
}

func head(content []byte) []byte {
	return content[:min(len(content), archive.HeadSize)]
}

// random is n bytes no compression shrinks.
func random(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.NewChaCha8([32]byte{}).Read(b)
	return b
}

func half(b []byte) []byte { return b[:len(b)/2] }

// readAll reads what c inflates of stream.
func readAll(c Codec, stream []byte) ([]byte, error) {
	rc, err := c.NewReader(bytes.NewReader(stream))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(rc)
}

func TestLibrary(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "every compression, in the order they are detected"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			var got, extensions []string

			// Act
			for _, c := range Library() {
				got = append(got, c.Name())
				extensions = append(extensions, c.Extension())
			}

			// Assert
			assert.Equal(t, names, got)
			for i, name := range names {
				assert.Equal(t, "."+name, extensions[i])
			}
		})
	}
}

// detected is the name of the first codec detecting head, "" for none.
func detected(t *testing.T, head []byte) string {
	t.Helper()
	for _, c := range Library() {
		if c.Detect(t.Context(), head) {
			return c.Name()
		}
	}
	return ""
}

func TestLibraryDetect(t *testing.T) {
	type testCase struct {
		name string
		head []byte
		want string
	}
	tests := []testCase{
		{name: "a gzip is not the library's", head: []byte("\x1f\x8b\x08\x00\x00\x00\x00\x00")},
		{name: "a tar", head: head(tarOf(t, "a", "x"))},
		{name: "a zip", head: []byte("PK\x03\x04rest")},
		{name: "text", head: []byte("hello, world\n")},
		{name: "a zlib stream, not detected", head: []byte("x\x9c\x01\x00\x00\xff\xff")},
		{name: "a cut-off lzip file", head: []byte("LZIP\x01\x0c")},
		{name: "a head too short", head: []byte("\x28")},
		{name: "no head"},
		// The library's guess needs 1KiB inflated from the head: DetectFile is what reads it.
		{name: "an incompressible brotli stream is not detected from its head", head: head(compress(t, "br", random(64<<10)))},
	}
	for _, name := range names {
		tests = append(tests, testCase{name: "a " + name + " stream", head: head(compress(t, name, []byte("hello, world"))), want: name})
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			h := tc.head

			// Act
			got := detected(t, h)

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestLibraryNewReader(t *testing.T) {
	type testCase struct {
		name    string
		codec   string
		content []byte
		want    []byte
		wantErr bool
	}
	var tests []testCase
	for _, name := range names {
		tests = append(tests,
			testCase{name: "a " + name + " stream", codec: name, content: compress(t, name, []byte("hello, world")), want: []byte("hello, world")},
			testCase{name: "a truncated " + name + " stream", codec: name, content: half(compress(t, name, random(64<<10))), wantErr: true},
		)
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			c := codecNamed(t, tc.codec)

			// Act
			got, err := readAll(c, tc.content)

			// Assert
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// zstdFrame is an empty zstd frame declaring a window of 1<<windowLog bytes.
func zstdFrame(windowLog byte) []byte {
	return []byte{0x28, 0xb5, 0x2f, 0xfd, 0x00, (windowLog - 10) << 3, 0x01, 0x00, 0x00}
}

// xzStream is content compressed with an xz dictionary of size bytes.
func xzStream(t *testing.T, size int, content []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	w, err := xzwriter.WriterConfig{DictCap: size}.NewWriter(&b)
	require.NoError(t, err)
	_, err = w.Write(content)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return b.Bytes()
}

// TestCodecsWindowMax checks zstd and xz accept every window their encoders write by
// default, whatever the content's size, and refuse one over their fixed cap before
// allocating it, naming that cap.
func TestLibraryWindowMax(t *testing.T) {
	small := []byte("hello")
	// large is over zstd's first block, so the default window is declared as written.
	large := bytes.Repeat([]byte("hello, world\n"), 32<<10)
	tests := []struct {
		name    string
		codec   string
		stream  []byte
		want    []byte
		wantErr error
		wantMsg string
	}{
		{name: "a small zstd stream of the default window", codec: "zst", stream: compress(t, "zst", small), want: small},
		{name: "a large zstd stream of the default window", codec: "zst", stream: compress(t, "zst", large), want: large},
		{name: "a zstd window of the cap", codec: "zst", stream: zstdFrame(27), want: []byte{}},
		{name: "a zstd window over the cap is refused", codec: "zst", stream: zstdFrame(28), wantErr: zstd.ErrWindowSizeExceeded,
			wantMsg: "over the 128 MiB the decoder allows"},
		{name: "an xz stream of the default dictionary", codec: "xz", stream: compress(t, "xz", small), want: small},
		{name: "an xz dictionary of the cap, xz -9's", codec: "xz", stream: xzStream(t, 64<<20, small), want: small},
		{name: "an xz dictionary over the cap is refused", codec: "xz", stream: xzStream(t, 128<<20, small), wantErr: fastxz.ErrMemlimit,
			wantMsg: "over the 64 MiB the decoder allows"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			c := codecNamed(t, tc.codec)

			// Act
			got, err := readAll(c, tc.stream)

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Contains(t, err.Error(), tc.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestBrotliDetectFile(t *testing.T) {
	tests := []struct {
		name string
		file []byte
		want bool
	}{
		{name: "an incompressible stream", file: compress(t, "br", random(256<<10)), want: true},
		{name: "a small incompressible stream", file: compress(t, "br", random(600)), want: true},
		{name: "text", file: compress(t, "br", []byte("hello, world")), want: true},
		{name: "a truncated stream, which fails when it is read", file: half(compress(t, "br", random(1<<10))), want: true},
		{name: "random bytes", file: random(128 << 10)},
		{name: "a gzip", file: []byte("\x1f\x8b\x08\x00\x00\x00\x00\x00\x00\x03\xcb\x48\xcd\xc9\xc9\x07\x00")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			b, ok := codecNamed(t, "br").(FileDetector)
			require.True(t, ok)

			// Act
			got := b.DetectFile(t.Context(), bytes.NewReader(tc.file))

			// Assert
			assert.Equal(t, tc.want, got)
		})
	}
}

type archiverCase struct {
	name    string
	codec   string
	base    string
	content []byte
	want    string
	// wantDecodeErr is a decoder's error: the codec was detected, its stream failed.
	wantDecodeErr bool
	wantMsg       string
}

// TestCodecsWithArchiver checks each codec around a tar, through the composition and the
// engine: what is the codec's own, its detection and its decoder, and nothing the
// composition holds once for every codec.
func TestLibraryWithArchiver(t *testing.T) {
	// cutOff is a tar.<name> cut off in its first 6 bytes: a codec whose magic is longer
	// is not detected; the others are, and their decoders fail.
	cutOff := map[string]bool{"zst": true, "xz": true, "bz2": true, "lz4": true, "br": true}
	incompressible := random(256 << 10)
	tests := []archiverCase{
		{name: "an incompressible .br, detected by its name", codec: "br", base: "blob.br", content: compress(t, "br", incompressible),
			want: string(incompressible)},
		{name: "a tar.br whose first file is incompressible", codec: "br", base: "app.tar.br",
			content: compress(t, "br", tarOf(t, "blob", string(incompressible))), want: string(incompressible)},
		{name: "an incompressible brotli named otherwise is not supported", codec: "br", base: "blob.bin",
			content: compress(t, "br", incompressible), wantMsg: unsupported + " (br)"},
	}
	truncated := tarOf(t, "blob", string(random(64<<10)))
	for _, name := range names {
		head := archiverCase{name: "a tar." + name + " cut off in its first 6 bytes is not supported", codec: name, base: "cut.tar." + name,
			content: compress(t, name, truncated)[:6], wantMsg: unsupported}
		if cutOff[name] {
			head = archiverCase{name: "a tar." + name + " cut off in its first 6 bytes fails to decode", codec: name, base: "cut.tar." + name,
				content: compress(t, name, truncated)[:6], wantDecodeErr: true}
		}
		tests = append(tests,
			archiverCase{name: "a tar." + name, codec: name, base: "app.tar." + name, content: compress(t, name, tarOf(t, "blob", "hello")), want: "hello"},
			archiverCase{name: "a truncated tar." + name + " fails to decode", codec: name, base: "cut.tar." + name,
				content: half(compress(t, name, truncated)), wantDecodeErr: true},
			head,
		)
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			a := archive.New(config.Archive{}, New(codecNamed(t, tc.codec), archivetar.Format{}))
			path := writeFile(t, tc.base, tc.content)

			// Act
			got, err := a.Read(t.Context(), path, "blob")

			// Assert
			switch {
			case tc.wantDecodeErr:
				require.Error(t, err)
				assert.NotContains(t, err.Error(), unsupported)
			case tc.wantMsg != "":
				require.ErrorContains(t, err, tc.wantMsg)
			default:
				require.NoError(t, err)
				assert.Equal(t, tc.want, string(got))
			}
		})
	}
}
