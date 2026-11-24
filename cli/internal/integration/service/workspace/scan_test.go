package workspace

import (
	"fmt"
	"io"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testChunk is small, so a short text straddles chunk boundaries.
const testChunk = 16

type scanCase struct {
	name    string
	content io.Reader
	want    bool
	wantErr error
}

// straddling places text and tail at every offset across the first chunks.
func straddling(text, tail string, want bool) []scanCase {
	var cases []scanCase
	for off := range 3 * testChunk {
		content, at := strings.Repeat("-", off)+text+tail, fmt.Sprintf("%q at offset %d", text+tail, off)
		cases = append(cases,
			scanCase{name: at, content: strings.NewReader(content), want: want},
			scanCase{name: at + ", one byte at a time", content: iotest.OneByteReader(strings.NewReader(content)), want: want},
			scanCase{name: at + ", half reads", content: iotest.HalfReader(strings.NewReader(content)), want: want},
		)
	}
	return cases
}

func TestContains(t *testing.T) {
	long := strings.Repeat("0123456789", 5)
	tests := []struct {
		text  string
		cases []scanCase
	}{
		{text: "needle", cases: straddling("needle", "--", true)},
		{text: "needle", cases: straddling("needl", "-e", false)},
		{text: "aab", cases: straddling("aaab", "", true)},
		{text: long, cases: straddling(long, "-", true)},
		{text: long, cases: straddling(long[:len(long)-1], "-", false)},
		{text: "needle", cases: []scanCase{
			{name: "at the end, with EOF", content: iotest.DataErrReader(strings.NewReader("------needle")), want: true},
			{name: "absent", content: strings.NewReader(strings.Repeat("-", 5*testChunk))},
			{name: "an empty reader", content: strings.NewReader("")},
			{name: "a read error", content: iotest.ErrReader(errBoom), wantErr: errBoom},
			{name: "a read error after a partial text", content: io.MultiReader(strings.NewReader("--need"), iotest.ErrReader(errBoom)), wantErr: errBoom},
			{name: "found before a read error", content: io.MultiReader(strings.NewReader("--needle"), iotest.ErrReader(errBoom)), want: true},
			{name: "reads of no bytes", content: &stutter{r: strings.NewReader("--needle")}, want: true},
		}},
		{text: "", cases: []scanCase{
			{name: "an empty text is in every content", content: strings.NewReader("x"), want: true},
			{name: "an empty text is in an empty content", content: strings.NewReader(""), want: true},
		}},
	}
	for _, group := range tests {
		for _, tt := range group.cases {
			t.Run(fmt.Sprintf("%q %s", group.text, tt.name), func(t *testing.T) {
				// Act
				got, err := contains(tt.content, group.text, testChunk)

				// Assert
				if tt.wantErr != nil {
					require.ErrorIs(t, err, tt.wantErr)
					return
				}
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
			})
		}
	}
}

func TestMatches(t *testing.T) {
	tests := []struct {
		re    *regexp.Regexp
		cases []scanCase
	}{
		{re: regexp.MustCompile(`ne+dle`), cases: straddling("neeeedle", "--", true)},
		{re: regexp.MustCompile(`ne+dle`), cases: straddling("needl", "--", false)},
		{re: regexp.MustCompile(`ne+dle`), cases: []scanCase{
			{name: "absent", content: strings.NewReader(strings.Repeat("-", 5*testChunk))},
			{name: "a read error", content: iotest.ErrReader(errBoom), wantErr: errBoom},
			{name: "a read error after a partial match", content: io.MultiReader(strings.NewReader("--nee"), iotest.ErrReader(errBoom)), wantErr: errBoom},
			{name: "found before a read error", content: io.MultiReader(strings.NewReader("--needle"), iotest.ErrReader(errBoom)), want: true},
		}},
		{re: regexp.MustCompile(`^v`), cases: []scanCase{
			{name: "anchored at the start", content: strings.NewReader("v1.0.0"), want: true},
			{name: "not at the start", content: strings.NewReader("-v1.0.0")},
		}},
		{re: regexp.MustCompile(`\d\z`), cases: []scanCase{
			{name: "anchored at EOF, past a chunk", content: strings.NewReader(strings.Repeat("-", 3*testChunk) + "1"), want: true},
			{name: "not at EOF", content: strings.NewReader("1-")},
		}},
		{re: regexp.MustCompile(`\x{FFFD}`), cases: []scanCase{
			{name: "invalid UTF-8 reads as the replacement rune, as on bytes", content: strings.NewReader("a\xffb"), want: true},
		}},
	}
	for _, group := range tests {
		for _, tt := range group.cases {
			t.Run(fmt.Sprintf("%s %s", group.re, tt.name), func(t *testing.T) {
				// Act
				got, err := matches(tt.content, group.re, testChunk)

				// Assert
				if tt.wantErr != nil {
					require.ErrorIs(t, err, tt.wantErr)
					return
				}
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
			})
		}
	}
}

// stutter returns no bytes and no error on every other read.
type stutter struct {
	r    io.Reader
	idle bool
}

func (s *stutter) Read(p []byte) (int, error) {
	s.idle = !s.idle
	if s.idle {
		return 0, nil
	}
	return s.r.Read(p)
}

// filler serves '-' forever.
type filler struct{}

func (filler) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = '-'
	}
	return len(p), nil
}

// window fails the test when it is asked for more than max bytes at once.
type window struct {
	t   *testing.T
	max int
	r   io.Reader
}

func (w window) Read(p []byte) (int, error) {
	if len(p) > w.max {
		w.t.Errorf("asked for %d bytes at once, more than the window of %d", len(p), w.max)
	}
	return w.r.Read(p)
}

func TestScanHoldsAWindow(t *testing.T) {
	const size = 4 << 20
	tests := []struct {
		name   string
		window int
		scan   func(r io.Reader) (bool, error)
	}{
		{name: "contains", window: chunk + len("needle") - 1, scan: func(r io.Reader) (bool, error) { return Contains(r, "needle") }},
		{name: "matches", window: chunk, scan: func(r io.Reader) (bool, error) { return Matches(r, regexp.MustCompile(`ne+dle`)) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := window{t: t, max: tt.window, r: io.MultiReader(io.LimitReader(filler{}, size), strings.NewReader("needle"))}
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)

			// Act
			got, err := tt.scan(r)

			// Assert
			runtime.ReadMemStats(&after)
			require.NoError(t, err)
			assert.True(t, got)
			assert.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(size/4), "the scan holds a window, not the content")
		})
	}
}
