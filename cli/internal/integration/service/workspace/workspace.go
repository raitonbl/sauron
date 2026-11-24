// Package workspace fetches the files of a scenario's built-in tools into its folder, once per source.
package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"time"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

var (
	ErrTooLarge = errors.New("workspace: over the size limit")
	ErrNoDir    = errors.New("workspace: the scenario has no folder")
)

type FetchFunc func(ctx context.Context, w io.Writer) error

// Options bound each fetch. A MaxSize of 0 is no limit; fewer than 1 attempt is one.
type Options struct {
	MaxAttempts int
	// Backoff is the wait after the first failed attempt; it doubles after each.
	Backoff time.Duration
	MaxSize int64
}

// Workspace belongs to one scenario, whose steps run one at a time.
type Workspace struct {
	files service.FileState
	opts  Options
	paths map[string]string
	n     int
}

func New(files service.FileState, opts Options) *Workspace {
	return &Workspace{files: files, opts: opts, paths: map[string]string{}}
}

// MaxSize is the download limit, 0 when there is none, for a caller that knows a size
// before it fetches.
func (w *Workspace) MaxSize() int64 { return w.opts.MaxSize }

// Source is what a fetch writes: Key identifies it across the scenario, Name names its file.
type Source struct {
	Key, Name string
}

// Fetch returns the path of src's file: the one fetched before, else a new one,
// <scenario dir>/files/<n>/<base of Name>, at most Options.MaxSize. With an alias, it
// names the file alias, which is checked before anything is fetched.
func (w *Workspace) Fetch(ctx context.Context, src Source, alias string, fetch FetchFunc) (string, error) {
	return w.named(alias, func() (string, error) { return w.once(ctx, src, w.opts.MaxSize, fetch) })
}

// FetchAgain is Fetch into a new file, even when src was fetched before.
func (w *Workspace) FetchAgain(ctx context.Context, src Source, alias string, fetch FetchFunc) (string, error) {
	return w.named(alias, func() (string, error) { return w.download(ctx, src, w.opts.MaxSize, fetch) })
}

// Extract is Fetch for content already on disk, such as an archive's entry: Options.MaxSize
// bounds downloads only, so write is bounded by its own limit.
func (w *Workspace) Extract(ctx context.Context, src Source, alias string, write FetchFunc) (string, error) {
	return w.named(alias, func() (string, error) { return w.once(ctx, src, 0, write) })
}

func (w *Workspace) named(alias string, file func() (string, error)) (string, error) {
	if alias != "" {
		if err := step.CheckKey(alias); err != nil {
			return "", err
		}
	}
	p, err := file()
	if err != nil {
		return "", err
	}
	if alias != "" {
		if err := w.files.SetFile(alias, p); err != nil {
			return "", err
		}
	}
	return p, nil
}

func (w *Workspace) once(ctx context.Context, src Source, limit int64, fetch FetchFunc) (string, error) {
	if p, ok := w.paths[src.Key]; ok {
		return p, nil
	}
	return w.download(ctx, src, limit, fetch)
}

// download writes to a .part file, renamed once an attempt succeeds; a failed download
// leaves no folder.
func (w *Workspace) download(ctx context.Context, src Source, limit int64, fetch FetchFunc) (string, error) {
	name := baseName(src.Name)
	dir := w.files.Dir()
	if dir == "" {
		return "", ErrNoDir
	}
	w.n++
	folder := filepath.Join(dir, "files", strconv.Itoa(w.n))
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", fmt.Errorf("workspace: %w", err)
	}
	target := filepath.Join(folder, name)
	part := target + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", fmt.Errorf("workspace: %w", err)
	}
	err = errors.Join(w.attempts(ctx, f, limit, fetch), f.Close())
	if err == nil {
		err = os.Rename(part, target)
	}
	if err != nil {
		_ = os.RemoveAll(folder)
		return "", fmt.Errorf("workspace: fetch %s: %w", name, err)
	}
	w.paths[src.Key] = target
	return target, nil
}

// attempt empties f first. A failed write, limit included (0 is none), ends the fetch
// whatever the fetch makes of it.
func (*Workspace) attempt(ctx context.Context, f *os.File, limit int64, fetch FetchFunc) error {
	if err := f.Truncate(0); err != nil {
		return fmt.Errorf("workspace: %w", err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("workspace: %w", err)
	}
	lw := &limitWriter{w: f, limit: limit}
	err := fetch(ctx, lw)
	if lw.err != nil {
		return lw.err
	}
	return err
}

// LimitWriter writes to w until limit bytes, 0 being no limit: a write past it writes
// nothing and fails with ErrTooLarge.
func LimitWriter(w io.Writer, limit int64) io.Writer { return &limitWriter{w: w, limit: limit} }

type limitWriter struct {
	w       io.Writer
	limit   int64
	written int64
	err     error
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if l.limit > 0 && l.written+int64(len(p)) > l.limit {
		l.err = fmt.Errorf("%w: more than %d bytes", ErrTooLarge, l.limit)
		return 0, l.err
	}
	n, err := l.w.Write(p)
	l.written += int64(n)
	if err != nil {
		l.err = fmt.Errorf("workspace: %w", err)
		return n, l.err
	}
	return n, nil
}

// baseName keeps the last element of name, so a file never lands outside its folder.
func baseName(name string) string {
	base := path.Base(filepath.ToSlash(name))
	if base == "." || base == ".." || base == "/" {
		return "file"
	}
	return base
}
