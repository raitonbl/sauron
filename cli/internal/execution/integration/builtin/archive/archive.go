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

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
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
	// The type bits say what the entry is. Any type but a regular file or a directory
	// is refused; a format reports a hard link as fs.ModeIrregular.
	Mode fs.FileMode
	// True for an entry about the archive rather than in it, such as a tar's global header: it
	// counts toward max_entries and is otherwise skipped.
	Meta bool
}

func (e Entry) safeName() (string, error) {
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

type Reader interface {
	// Calls fn once per entry, in the archive's order. content can be read only during fn's own
	// call.
	Walk(fn func(e Entry, content io.Reader) error) error
	Close() error
}

type Format interface {
	Name() string
	Detect(ctx context.Context, head []byte) bool
	// A format that inflates reads through LimitInflated(ctx, stream, budget), so an operation never inflates past
	// its budget nor goes on once ctx is done. The engine bounds its own reads of the entries.
	Open(ctx context.Context, r io.ReaderAt, size int64, budget *Budget) (Reader, error)
}

// A Format that can also recognise an archive its head does not show, such as a zip behind a
// prefix. It is asked only once no format accepts the head.
type tailDetector interface {
	DetectFile(ctx context.Context, r io.ReaderAt, size int64) bool
}

// What it inflates of r draws on the budget, as in Open.
type StreamFormat interface {
	Format
	OpenStream(ctx context.Context, r io.Reader, budget *Budget) (Reader, error)
}

// Remembers each archive's check, so it belongs to one scenario, whose steps run one at a time: it
// takes no lock.
type Archiver struct {
	formats       []Format
	limits        config.Archive
	checkedByPath map[string]checkedArchive
}

// formats are tried in the order given.
func New(limits config.Archive, formats ...Format) *Archiver {
	return &Archiver{limits: limits, formats: formats, checkedByPath: map[string]checkedArchive{}}
}

// Valid while the file keeps that size and mtime.
type checkedArchive struct {
	size    int64
	modTime time.Time
	format  Format
	files   *catalogue
	err     error
	// What the walk drew on its budget. An operation that reuses the walk is charged it, so it
	// passes or fails as it would have walking.
	inflatedByCheck int64
}

func (a *Archiver) ShouldContain(ctx context.Context, path string, entries []service.EntryRow) error {
	return a.withCatalogue(ctx, path, entries, func(c *catalogue) error { return c.shouldContain(entries) })
}

func (a *Archiver) ShouldContainExactly(ctx context.Context, path string, entries []service.EntryRow) error {
	return a.withCatalogue(ctx, path, entries, func(c *catalogue) error {
		if err := c.shouldContain(entries); err != nil {
			return err
		}
		return c.everyFileMatched(entries)
	})
}

func (a *Archiver) ShouldNotContain(ctx context.Context, path string, entries []service.EntryRow) error {
	return a.withCatalogue(ctx, path, entries, func(c *catalogue) error { return c.shouldNotContain(entries) })
}

func (a *Archiver) ShouldContainEntry(ctx context.Context, path, entry string) error {
	return a.withCatalogue(ctx, path, nil, func(c *catalogue) error {
		if _, ok := c.positionByName[entry]; !ok {
			return &step.MismatchError{Expected: fmt.Sprintf("entry %q", entry), Actual: "no such entry", Err: fmt.Errorf("%w: no entry %q", expect.ErrNotMet, entry)}
		}
		return nil
	})
}

func (a *Archiver) ShouldNotContainEntry(ctx context.Context, path, entry string) error {
	return a.withCatalogue(ctx, path, nil, func(c *catalogue) error {
		if _, ok := c.positionByName[entry]; ok {
			return &step.MismatchError{Expected: fmt.Sprintf("no entry %q", entry), Actual: fmt.Sprintf("entry %q", entry), Err: fmt.Errorf("%w: has the entry %q", expect.ErrNotMet, entry)}
		}
		return nil
	})
}

// content is readable only during use's call, capped at archive.max_extracted_size. Every entry is
// safety-checked first; of two entries of one name the last is read. Both walks draw on one budget.
func (a *Archiver) Read(ctx context.Context, path, entry string, use func(content io.Reader) error) error {
	return a.open(ctx, path, func(src *openedArchive) error {
		c, err := a.checkedCatalogue(ctx, src)
		if err != nil {
			return err
		}
		at, ok := c.positionByName[entry]
		if !ok {
			return fmt.Errorf("%w: no entry %q", expect.ErrNotMet, entry)
		}
		target := c.files[at].ordinal
		return src.walk(ctx, func(i int, e Entry, content io.Reader) error {
			if i != target {
				return nil
			}
			if err := use(src.limitRead(content)); err != nil {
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

// Rows that check no content are answered by the cached check; otherwise one walk reads, once,
// only the entries a size or digest row matches.
func (a *Archiver) withCatalogue(ctx context.Context, path string, rows []service.EntryRow, use func(*catalogue) error) error {
	return a.open(ctx, path, func(src *openedArchive) error {
		var c *catalogue
		var err error
		if slices.ContainsFunc(rows, func(e service.EntryRow) bool { return e.Size != nil || e.SHA256 != "" }) {
			c, err = src.buildCatalogue(ctx, rows)
		} else {
			c, err = a.checkedCatalogue(ctx, src)
		}
		if err != nil {
			return err
		}
		return use(c)
	})
}

// Walked once per path while the file keeps its size and mtime: success and safety verdicts are
// cached; any other failure, such as a done ctx, is walked again.
func (a *Archiver) checkedCatalogue(ctx context.Context, src *openedArchive) (*catalogue, error) {
	if c, ok := a.reusable(src); ok {
		src.budget.charge(c.inflatedByCheck)
		return c.files, c.err
	}
	before := src.budget.left()
	files, err := src.buildCatalogue(ctx, nil)
	if err == nil || errors.Is(err, errUnsafeEntry) || errors.Is(err, errTooManyEntries) || errors.Is(err, errTooLarge) {
		a.checkedByPath[src.path] = checkedArchive{
			size: src.size, modTime: src.modTime, format: src.format,
			files: files, err: err, inflatedByCheck: before - src.budget.left(),
		}
	}
	return files, err
}

// One call to use, every walk it makes included, draws on one budget of extracted bytes.
func (a *Archiver) open(ctx context.Context, path string, use func(*openedArchive) error) error {
	f, err := os.Open(path) //nolint:gosec // a scenario file, named by the toolkit
	if err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	defer func() { _ = f.Close() }()
	src, err := a.newOpenedArchive(ctx, path, f)
	if err == nil {
		err = use(src)
	}
	if err != nil {
		return fmt.Errorf("archive: %s: %w", path, err)
	}
	return nil
}

func (a *Archiver) newOpenedArchive(ctx context.Context, path string, f *os.File) (*openedArchive, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err //nolint:wrapcheck // open names the archive
	}
	src := &openedArchive{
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

func (a *Archiver) reusable(src *openedArchive) (checkedArchive, bool) {
	c, ok := a.checkedByPath[src.path]
	return c, ok && c.size == src.size && c.modTime.Equal(src.modTime)
}

func (a *Archiver) detect(ctx context.Context, f *os.File, size int64) (Format, error) {
	head := make([]byte, HeadSize)
	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err //nolint:wrapcheck // open names the archive
	}
	format, ok := a.firstAcceptingFormat(ctx, head[:n], f, size)
	if !ok {
		names := make([]string, len(a.formats))
		for j, format := range a.formats {
			names[j] = format.Name()
		}
		return nil, fmt.Errorf("%w (%s)", errUnsupported, strings.Join(names, ", "))
	}
	return format, nil
}

func (a *Archiver) firstAcceptingFormat(ctx context.Context, head []byte, r io.ReaderAt, size int64) (Format, bool) {
	for _, format := range a.formats {
		if format.Detect(ctx, head) {
			return format, true
		}
	}
	for _, format := range a.formats {
		if t, ok := format.(tailDetector); ok && t.DetectFile(ctx, r, size) {
			return format, true
		}
	}
	return nil, false
}

type openedArchive struct {
	path       string
	r          io.ReaderAt
	size       int64
	modTime    time.Time
	format     Format
	maxEntries int
	budget     *Budget
}

// visit gets a file entry only once every entry before it passed the safety rules. errStop or a done
// ctx ends the walk, before the next entry or within an entry's content.
func (s *openedArchive) walk(ctx context.Context, visit func(i int, e Entry, content io.Reader) error) error {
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
		name, err := e.safeName()
		if err != nil || e.Mode.IsDir() {
			return err
		}
		e.Name = name
		return visit(walked-1, e, &contextReader{ctx: ctx, r: content})
	})
	if errors.Is(err, errStop) {
		return nil
	}
	return err
}

func (s *openedArchive) copy(w io.Writer, e Entry, content io.Reader) (int64, error) {
	n, err := io.Copy(w, s.limitRead(content))
	if err != nil {
		return n, fmt.Errorf("%s: %w", e.Name, err)
	}
	return n, nil
}

func (s *openedArchive) limitRead(content io.Reader) io.Reader {
	if s.budget == nil {
		return content
	}
	return &budgetReader{r: content, left: &s.budget.leftToRead}
}
