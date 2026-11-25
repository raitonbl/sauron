// Package archive holds every archive rule; a Format only walks the entries it recognises.
package archive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
)

const HeadSize = 512

var (
	errUnsupported    = errors.New("not a supported archive")
	errUnsafeEntry    = errors.New("unsafe entry")
	errTooManyEntries = errors.New("more entries than archive.max_entries")
	errTooLarge       = errors.New("extracts to more than archive.max_extracted_size")
	errStop           = errors.New("stop")
)

type Entry struct {
	Name string
	// Mode's type bits say what the entry is. Any type but a regular file or a directory
	// is refused; a format reports a hard link as fs.ModeIrregular.
	Mode fs.FileMode
	// Meta is about the archive rather than in it, such as a tar's global header: it
	// counts toward max_entries and is otherwise skipped.
	Meta bool
}

type Reader interface {
	// Walk calls fn once per entry, in the archive's order. content can be read only
	// during fn's own call.
	Walk(fn func(e Entry, content io.Reader) error) error
	Close() error
}

type Format interface {
	Name() string
	Detect(ctx context.Context, head []byte) bool
	// Open is the archive's Reader. A format that inflates the archive reads what it
	// inflates through Limit(ctx, stream, budget), so the operation never inflates more
	// than its budget, read by the engine or not, nor goes on once ctx is done. The engine
	// bounds what it reads of the entries itself.
	Open(ctx context.Context, r io.ReaderAt, size int64, budget *Budget) (Reader, error)
}

// TailDetector is a Format that can also recognise an archive its head does not show,
// such as a zip behind a prefix. It is asked only once no format accepts the head.
type TailDetector interface {
	DetectFile(ctx context.Context, r io.ReaderAt, size int64) bool
}

// StreamFormat is a Format that can also be read front to back. What it inflates of r
// draws on the budget, as in Open.
type StreamFormat interface {
	Format
	OpenStream(ctx context.Context, r io.Reader, budget *Budget) (Reader, error)
}

// Archiver remembers each archive's check, so it belongs to one scenario, whose steps run
// one at a time: it takes no lock.
type Archiver struct {
	formats []Format
	limits  config.Archive
	checked map[string]checked
}

// New is an Archiver of the formats, detected in the order given.
func New(limits config.Archive, formats ...Format) *Archiver {
	return &Archiver{limits: limits, formats: formats, checked: map[string]checked{}}
}

// checked is what the check walk of the file at a path found, valid while the file keeps
// that size and mtime: its format, and its file entries or why it is refused.
type checked struct {
	size    int64
	modTime time.Time
	format  Format
	files   *catalogue
	err     error
	// inflated is what the walk drew on its budget. An operation that reuses the walk is
	// charged it, so it passes or fails as it would have walking.
	inflated int64
}

func (a *Archiver) ShouldContain(ctx context.Context, path string, entries []service.Entry) error {
	return a.onFiles(ctx, path, entries, func(c *catalogue) error { return c.shouldContain(entries) })
}

func (a *Archiver) ShouldContainExactly(ctx context.Context, path string, entries []service.Entry) error {
	return a.onFiles(ctx, path, entries, func(c *catalogue) error {
		if err := c.shouldContain(entries); err != nil {
			return err
		}
		return c.everyFileMatched(entries)
	})
}

func (a *Archiver) ShouldNotContain(ctx context.Context, path string, entries []service.Entry) error {
	return a.onFiles(ctx, path, entries, func(c *catalogue) error { return c.shouldNotContain(entries) })
}

func (a *Archiver) ShouldContainEntry(ctx context.Context, path, entry string) error {
	return a.onFiles(ctx, path, nil, func(c *catalogue) error {
		if _, ok := c.index[entry]; !ok {
			return fmt.Errorf("%w: no entry %q", expect.ErrNotMet, entry)
		}
		return nil
	})
}

func (a *Archiver) ShouldNotContainEntry(ctx context.Context, path, entry string) error {
	return a.onFiles(ctx, path, nil, func(c *catalogue) error {
		if _, ok := c.index[entry]; ok {
			return fmt.Errorf("%w: has the entry %q", expect.ErrNotMet, entry)
		}
		return nil
	})
}

// Read calls use with the content of the file entry, straight from the archive and
// readable only during use's call; what use reads is capped at archive.max_extracted_size.
// The check (index) has seen every entry and found the last of that name, so use never sees
// an unsafe archive; a second walk stops at it. Both walks draw on one budget.
func (a *Archiver) Read(ctx context.Context, path, entry string, use func(content io.Reader) error) error {
	return a.open(ctx, path, func(src *source) error {
		c, err := a.index(ctx, src)
		if err != nil {
			return err
		}
		at, ok := c.index[entry]
		if !ok {
			return fmt.Errorf("%w: no entry %q", expect.ErrNotMet, entry)
		}
		target := c.files[at].ordinal
		return src.walk(ctx, func(i int, e Entry, content io.Reader) error {
			if i != target {
				return nil
			}
			if err := use(src.limit(content)); err != nil {
				return fmt.Errorf("%s: %w", e.Name, err)
			}
			return errStop
		})
	})
}

func (a *Archiver) Extract(ctx context.Context, path, entry string, w io.Writer) error {
	return a.Read(ctx, path, entry, func(content io.Reader) error {
		_, err := io.Copy(w, content)
		return err //nolint:wrapcheck // Read names the entry
	})
}

// onFiles runs use on the archive's file entries. Rows that check no content are answered
// by the check (index); otherwise one walk reads an entry's content, once, only when a row's
// glob matches it and the row checks its size or digest.
func (a *Archiver) onFiles(ctx context.Context, path string, rows []service.Entry, use func(*catalogue) error) error {
	return a.open(ctx, path, func(src *source) error {
		var c *catalogue
		var err error
		if slices.ContainsFunc(rows, func(e service.Entry) bool { return e.Size != nil || e.SHA256 != "" }) {
			c, err = src.catalogue(ctx, rows)
		} else {
			c, err = a.index(ctx, src)
		}
		if err != nil {
			return err
		}
		return use(c)
	})
}

// index is the archive's file entries, found by a walk that reads no content and is the
// operation's first. That check is walked once per path while the file keeps its size and
// mtime; its success and its safety verdicts are reused as they are, while a failure of
// another kind, such as a done ctx, is walked again.
func (a *Archiver) index(ctx context.Context, src *source) (*catalogue, error) {
	if c, ok := a.reusable(src); ok {
		src.budget.charge(c.inflated)
		return c.files, c.err
	}
	before := src.budget.left()
	files, err := src.catalogue(ctx, nil)
	if err == nil || errors.Is(err, errUnsafeEntry) || errors.Is(err, errTooManyEntries) || errors.Is(err, errTooLarge) {
		a.checked[src.path] = checked{
			size: src.size, modTime: src.modTime, format: src.format,
			files: files, err: err, inflated: before - src.budget.left(),
		}
	}
	return files, err
}

// open runs use on the archive at path in its detected format. One call to use, every
// walk it makes included, draws on one budget of extracted bytes.
func (a *Archiver) open(ctx context.Context, path string, use func(*source) error) error {
	f, err := os.Open(path) //nolint:gosec // a scenario file, named by the toolkit
	if err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	defer func() { _ = f.Close() }()
	src, err := a.source(ctx, path, f)
	if err == nil {
		err = use(src)
	}
	if err != nil {
		return fmt.Errorf("archive: %s: %w", path, err)
	}
	return nil
}

// source is the open file, in the format its check found while the file is unchanged.
func (a *Archiver) source(ctx context.Context, path string, f *os.File) (*source, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err //nolint:wrapcheck // open names the archive
	}
	src := &source{
		path: path, r: f, size: info.Size(), modTime: info.ModTime(), maxEntries: a.limits.MaxEntries,
		budget: NewBudget(int64(a.limits.MaxExtractedSize)),
	}
	if c, ok := a.reusable(src); ok {
		src.format = c.format
		return src, nil
	}
	src.format, err = a.detect(ctx, f, src.size)
	return src, err
}

func (a *Archiver) reusable(src *source) (checked, bool) {
	c, ok := a.checked[src.path]
	return c, ok && c.size == src.size && c.modTime.Equal(src.modTime)
}

func (a *Archiver) detect(ctx context.Context, f *os.File, size int64) (Format, error) {
	head := make([]byte, HeadSize)
	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err //nolint:wrapcheck // open names the archive
	}
	format, ok := a.format(ctx, head[:n], f, size)
	if !ok {
		names := make([]string, len(a.formats))
		for j, format := range a.formats {
			names[j] = format.Name()
		}
		return nil, fmt.Errorf("%w (%s)", errUnsupported, strings.Join(names, ", "))
	}
	return format, nil
}

// format is the first format accepting the head, else the first TailDetector accepting
// the whole file.
func (a *Archiver) format(ctx context.Context, head []byte, r io.ReaderAt, size int64) (Format, bool) {
	for _, format := range a.formats {
		if format.Detect(ctx, head) {
			return format, true
		}
	}
	for _, format := range a.formats {
		if t, ok := format.(TailDetector); ok && t.DetectFile(ctx, r, size) {
			return format, true
		}
	}
	return nil, false
}

type source struct {
	path       string
	r          io.ReaderAt
	size       int64
	modTime    time.Time
	format     Format
	maxEntries int
	budget     *Budget
}

// walk calls visit with the ordinal and the normalised entry of each file entry, once
// every entry before it passed the safety rules. visit returning errStop ends the walk,
// and so does ctx, before the next entry or within an entry's content.
func (s *source) walk(ctx context.Context, visit func(i int, e Entry, content io.Reader) error) error {
	r, err := s.format.Open(ctx, s.r, s.size, s.budget)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	walked := 0
	err = r.Walk(func(e Entry, content io.Reader) error {
		if err := ctx.Err(); err != nil {
			return err //nolint:wrapcheck // open names the archive
		}
		walked++
		if s.maxEntries > 0 && walked > s.maxEntries {
			return fmt.Errorf("%w: at most %d", errTooManyEntries, s.maxEntries)
		}
		if e.Meta {
			return nil
		}
		name, err := check(e)
		if err != nil || e.Mode.IsDir() {
			return err
		}
		e.Name = name
		return visit(walked-1, e, &live{ctx: ctx, r: content})
	})
	if errors.Is(err, errStop) {
		return nil
	}
	return err
}

// check is the entry's normalised name, once it is known to stay inside the folder it
// would be extracted to.
func check(e Entry) (string, error) {
	switch {
	case e.Mode&fs.ModeSymlink != 0:
		return "", fmt.Errorf("%w: %q is a symbolic link", errUnsafeEntry, e.Name)
	case e.Mode&fs.ModeDevice != 0:
		return "", fmt.Errorf("%w: %q is a device", errUnsafeEntry, e.Name)
	case e.Mode&fs.ModeNamedPipe != 0:
		return "", fmt.Errorf("%w: %q is a named pipe", errUnsafeEntry, e.Name)
	case !e.Mode.IsRegular() && !e.Mode.IsDir():
		return "", fmt.Errorf("%w: %q is neither a file nor a folder", errUnsafeEntry, e.Name)
	}
	name := strings.ReplaceAll(e.Name, `\`, "/")
	if strings.HasPrefix(name, "/") || (len(name) >= 2 && name[1] == ':') {
		return "", fmt.Errorf("%w: %q is an absolute path", errUnsafeEntry, e.Name)
	}
	if slices.Contains(strings.Split(name, "/"), "..") {
		return "", fmt.Errorf("%w: %q leaves its folder", errUnsafeEntry, e.Name)
	}
	return path.Clean(e.Name), nil
}

func (s *source) copy(w io.Writer, e Entry, content io.Reader) (int64, error) {
	n, err := io.Copy(w, s.limit(content))
	if err != nil {
		return n, fmt.Errorf("%s: %w", e.Name, err)
	}
	return n, nil
}

// limit is content drawing on what the engine may still read.
func (s *source) limit(content io.Reader) io.Reader {
	if s.budget == nil {
		return content
	}
	return &capped{r: content, left: &s.budget.read}
}
