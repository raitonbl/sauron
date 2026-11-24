package archive

import (
	"bytes"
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
	"testing/iotest"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/plugin-sdk/step"
	"github.com/stretchr/testify/require"
)

var errBoom = errors.New("boom")

// fake is a Format whose archives are its magic followed by anything; what it lists is
// set by the test, not read from the file.
type fake struct {
	name    string
	magic   string
	members []member
	openErr error
	walkErr error
	// inflated, when set, is what each walk inflates before the entries, as a compressed
	// format inflates headers and bodies no one reads; the fake then reads everything
	// through Limit, as such a format does.
	inflated string
	// walks, when set, counts the walks, one per Open.
	walks *int
}

type tail struct {
	fake
	accept bool
}

func (t tail) DetectFile(context.Context, io.ReaderAt, int64) bool { return t.accept }

// member is one entry of a fake archive; a zero mode is a regular file.
type member struct {
	name    string
	body    string
	mode    fs.FileMode
	meta    bool
	readErr error
	// hole is a body the fake makes up rather than inflates, as a tar's sparse holes.
	hole bool
	// onRead, when set, is called on the first read of the content.
	onRead func()
}

type hooked struct {
	r      io.Reader
	onRead func()
}

func (h *hooked) Read(p []byte) (int, error) {
	if h.onRead != nil {
		h.onRead()
		h.onRead = nil
	}
	return h.r.Read(p)
}

func (f fake) Name() string { return f.name }

func (f fake) Detect(_ context.Context, head []byte) bool {
	return bytes.HasPrefix(head, []byte(f.magic))
}

func (f fake) Open(ctx context.Context, _ io.ReaderAt, _ int64, budget *Budget) (Reader, error) {
	if f.walks != nil {
		*f.walks++
	}
	if f.openErr != nil {
		return nil, f.openErr
	}
	return fakeReader{ctx: ctx, f: f, budget: budget}, nil
}

type fakeReader struct {
	ctx    context.Context
	f      fake
	budget *Budget
}

func (r fakeReader) Walk(fn func(Entry, io.Reader) error) error {
	stream := func(r io.Reader) io.Reader { return r }
	if r.f.inflated != "" {
		stream = func(s io.Reader) io.Reader { return Limit(r.ctx, s, r.budget) }
	}
	if _, err := io.Copy(io.Discard, stream(strings.NewReader(r.f.inflated))); err != nil {
		return err
	}
	for _, m := range r.f.members {
		content := stream(strings.NewReader(m.body))
		if m.hole {
			content = strings.NewReader(m.body)
		}
		if m.readErr != nil {
			content = iotest.ErrReader(m.readErr)
		}
		if m.onRead != nil {
			content = &hooked{r: content, onRead: m.onRead}
		}
		if err := fn(Entry{Name: m.name, Mode: m.mode, Meta: m.meta}, content); err != nil {
			return err
		}
	}
	return r.f.walkErr
}

func (fakeReader) Close() error { return nil }

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "archive.fake")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func arrange(t *testing.T, limits config.Archive, members ...member) (*Archiver, string) {
	t.Helper()
	return New(limits, fake{name: "fake", magic: "FAKE", members: members}), writeFile(t, "FAKE")
}

// standard is an archive of two files under a folder, with the folder's own entry.
var standard = []member{
	{name: "bin/", mode: fs.ModeDir},
	{name: "bin/app", body: "binary"},
	{name: "README.md", body: "hello"},
}

func sum(s string) string {
	d := sha256.Sum256([]byte(s))
	return hex.EncodeToString(d[:])
}

func row(t *testing.T, glob string, size *int64, sha string) service.Entry {
	t.Helper()
	g, err := step.ParseGlob(glob)
	require.NoError(t, err)
	e := service.Entry{Glob: g, SHA256: sha}
	if size != nil {
		s := step.Size(*size)
		e.Size = &s
	}
	return e
}
