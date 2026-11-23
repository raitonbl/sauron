// Package workspace fetches the files of one scenario's built-in tools into its folder:
// each source once, by key, retried when it may succeed later, and capped in size.
// Scenario files are real OS files, which steps and plugins share by path, so it uses os.
package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"time"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

var (
	// ErrRetryable is matched by the errors Retryable marks.
	ErrRetryable = errors.New("workspace: retryable")
	// ErrTooLarge is returned when a fetch writes more than Options.MaxSize.
	ErrTooLarge = errors.New("workspace: over the size limit")
	// ErrNoDir is returned by a fetch before the scenario has its folder.
	ErrNoDir = errors.New("workspace: the scenario has no folder")
)

// FetchFunc writes a source's content to w, once per attempt.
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
	// paths maps each source's key to the file last fetched for it.
	paths map[string]string
	n     int
}

func New(files service.FileState, opts Options) *Workspace {
	return &Workspace{files: files, opts: opts, paths: map[string]string{}}
}

// Retryable marks err as one another attempt may not meet: a transport error, a stalled
// connection, a truncated body, an HTTP 5xx or 429. Its message stays err's.
func Retryable(err error) error {
	if err == nil {
		return nil
	}
	return retryable{err}
}

// Redact drops the user and the query of the URL in err's *url.Error, which net/http writes
// whole in its message: a signed URL carries its signature in the query. A wrapping error
// keeps the message it was made with, so Redact goes before any wrapping.
func Redact(err error) error {
	if ue, ok := errors.AsType[*url.Error](err); ok {
		ue.URL = RedactURL(ue.URL)
	}
	return err
}

// RedactURL is rawURL without its user, query and fragment; text that does not parse is
// replaced, never quoted.
func RedactURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "<invalid URL>"
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
	return u.String()
}

func RetryableStatus(code int) bool {
	return code == http.StatusTooManyRequests || code >= http.StatusInternalServerError
}

type retryable struct{ err error }

func (r retryable) Error() string        { return r.err.Error() }
func (r retryable) Unwrap() error        { return r.err }
func (r retryable) Is(target error) bool { return target == ErrRetryable } //nolint:errorlint // ErrRetryable is a sentinel

// Fetch returns the path of key's file: the one fetched before, unless again, else a new
// one, <scenario dir>/files/<n>/<base of name>, at most Options.MaxSize. With an alias,
// it names the file alias, which is checked before anything is fetched.
func (w *Workspace) Fetch(ctx context.Context, key, name, alias string, again bool, fetch FetchFunc) (string, error) {
	return w.fetch(ctx, key, name, alias, again, w.opts.MaxSize, fetch)
}

// Extract is Fetch for content already on disk, such as an archive's entry: Options.MaxSize
// bounds downloads only, so write is bounded by its own limit.
func (w *Workspace) Extract(ctx context.Context, key, name, alias string, write FetchFunc) (string, error) {
	return w.fetch(ctx, key, name, alias, false, 0, write)
}

func (w *Workspace) fetch(ctx context.Context, key, name, alias string, again bool, limit int64, fetch FetchFunc) (string, error) {
	if alias != "" {
		if err := step.CheckKey(alias); err != nil {
			return "", err //nolint:wrapcheck // it names the alias
		}
	}
	p, ok := w.paths[key]
	if !ok || again {
		var err error
		if p, err = w.download(ctx, baseName(name), limit, fetch); err != nil {
			return "", err
		}
		w.paths[key] = p
	}
	if alias != "" {
		if err := w.files.SetFile(alias, p); err != nil {
			return "", err //nolint:wrapcheck // the State names the file
		}
	}
	return p, nil
}

// download writes to a .part file, renamed once an attempt succeeds; a failed download
// leaves no folder.
func (w *Workspace) download(ctx context.Context, name string, limit int64, fetch FetchFunc) (string, error) {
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
	err = errors.Join(w.attempts(ctx, name, f, limit, fetch), f.Close())
	if err == nil {
		err = os.Rename(part, target)
	}
	if err != nil {
		_ = os.RemoveAll(folder)
		return "", fmt.Errorf("workspace: fetch %s: %w", name, err)
	}
	return target, nil
}

func (w *Workspace) attempts(ctx context.Context, name string, f *os.File, limit int64, fetch FetchFunc) error {
	attempts := max(w.opts.MaxAttempts, 1)
	delay := w.opts.Backoff
	for attempt := 1; ; attempt++ {
		err := w.attempt(ctx, f, limit, fetch)
		if err == nil {
			return nil
		}
		if attempt == attempts || !errors.Is(err, ErrRetryable) {
			return fmt.Errorf("attempt %d of %d: %w", attempt, attempts, err)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("%w after attempt %d: %w", ctx.Err(), attempt, err)
		case <-timer.C:
		}
		delay *= 2
	}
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
