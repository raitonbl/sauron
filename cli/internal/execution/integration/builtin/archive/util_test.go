package archive

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

var errBoom = errors.New("boom")

type opener = func(ctx context.Context, r io.ReaderAt, size int64, budget *Budget) Reader

// A zero mode is a regular file.
type member struct {
	name string
	body string
	mode fs.FileMode
	meta bool
	// When set, read in place of the body: one that fails, or one a format makes up rather than
	// inflates, as a tar's sparse holes.
	content io.Reader
}

// Accepts the heads that start with magic; Open answers open's Reader and err.
func newFormat(name, magic string, open opener, err error) *MockBasedFormat {
	f := &MockBasedFormat{}
	expectFormat(f, name, magic, open, err)
	return f
}

func newTailDetector(name, magic string, accept bool, open opener) *MockBasedTailDetector {
	f := &MockBasedTailDetector{}
	expectFormat(&f.MockBasedFormat, name, magic, open, nil)
	f.On("DetectFile", mock.Anything, mock.Anything, mock.Anything).Return(accept)
	return f
}

func expectFormat(f *MockBasedFormat, name, magic string, open opener, err error) {
	f.On("Name").Return(name)
	f.On("Detect", mock.Anything, mock.MatchedBy(func(head []byte) bool { return bytes.HasPrefix(head, []byte(magic)) })).Return(true)
	f.On("Detect", mock.Anything, mock.Anything).Return(false)
	f.On("Open", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(open, err)
}

// The walk gives the members as they are stored, then ends with err.
func walking(members []member, err error) opener {
	return func(context.Context, io.ReaderAt, int64, *Budget) Reader {
		return newReader(func(fn func(Entry, io.Reader) error) error {
			return give(fn, members, func(body string) io.Reader { return strings.NewReader(body) }, err)
		})
	}
}

// The walk inflates inflated before the entries, as a compressed format inflates headers and bodies
// no one reads; it reads everything through LimitInflated, as such a format does.
func inflating(inflated string, members []member, err error) opener {
	return func(ctx context.Context, _ io.ReaderAt, _ int64, budget *Budget) Reader {
		limit := func(s string) io.Reader { return LimitInflated(ctx, strings.NewReader(s), budget) }
		return newReader(func(fn func(Entry, io.Reader) error) error {
			if _, err := io.Copy(io.Discard, limit(inflated)); err != nil {
				return err
			}
			return give(fn, members, limit, err)
		})
	}
}

func newReader(walk func(fn func(Entry, io.Reader) error) error) *MockBasedReader {
	r := &MockBasedReader{}
	r.On("Walk", mock.Anything).Return(walk)
	r.On("Close").Return(nil)
	return r
}

func give(fn func(Entry, io.Reader) error, members []member, body func(string) io.Reader, err error) error {
	for _, m := range members {
		if err := fn(Entry{Name: m.name, Mode: m.mode, Meta: m.meta}, cmp.Or(m.content, body(m.body))); err != nil {
			return err
		}
	}
	return err
}

// Content whose first read calls cancel, then gives "x".
func cancelling(cancel context.CancelFunc) io.Reader {
	r := &MockBasedReader{}
	r.On("Read", mock.Anything).Run(func(args mock.Arguments) {
		cancel()
		args.Get(0).([]byte)[0] = 'x'
	}).Return(1, nil)
	return r
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "archive.fake")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func arrange(t *testing.T, limits config.Archive, members ...member) (*Archiver, string) {
	t.Helper()
	return New(limits, newFormat("fake", "FAKE", walking(members, nil), nil)), writeFile(t, "FAKE")
}

var standard = []member{
	{name: "bin/", mode: fs.ModeDir},
	{name: "bin/app", body: "binary"},
	{name: "README.md", body: "hello"},
}

func sum(s string) string {
	d := sha256.Sum256([]byte(s))
	return hex.EncodeToString(d[:])
}

func row(t *testing.T, glob string, size *int64, sha string) service.EntryRow {
	t.Helper()
	g, err := step.ParseGlob(glob)
	require.NoError(t, err)
	e := service.EntryRow{Glob: g, SHA256: sha}
	if size != nil {
		s := step.Size(*size)
		e.Size = &s
	}
	return e
}
