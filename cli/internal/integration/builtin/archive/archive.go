// Package archive checks and reads archives within the configuration's limits. The
// engine holds every rule; a Format only walks the entries of the archives it recognises.
package archive

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
)

// HeadSize is how many first bytes of an archive the formats detect it on.
const HeadSize = 512

var (
	errUnsupported    = errors.New("not a supported archive")
	errUnsafeEntry    = errors.New("unsafe entry")
	errTooManyEntries = errors.New("more entries than archive.max_entries")
	errTooLarge       = errors.New("extracts to more than archive.max_extracted_size")
	// errStop ends a walk once it has what it needs.
	errStop = errors.New("stop")
)

// Entry is one entry of an archive, as its format declares it.
type Entry struct {
	Name string
	// Mode's type bits say what the entry is. Any type but a regular file or a directory
	// is refused; a format reports a hard link as fs.ModeIrregular.
	Mode fs.FileMode
	// Size is as declared, never trusted for the limits.
	Size int64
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
	// Detect is whether head, an archive's first bytes (at most HeadSize), is this
	// format's.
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

type Archiver struct {
	limits  config.Archive
	formats []Format
}

// New is an Archiver of the formats, detected in the order given.
func New(limits config.Archive, formats ...Format) *Archiver {
	return &Archiver{limits: limits, formats: formats}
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

// Read is the content of the file entry, capped at archive.max_extracted_size.
func (a *Archiver) Read(ctx context.Context, path, entry string) ([]byte, error) {
	var content bytes.Buffer
	if err := a.Extract(ctx, path, entry, &content); err != nil {
		return nil, err
	}
	return content.Bytes(), nil
}

// Extract writes the content of the file entry to w. A first walk checks every entry and
// finds the last of that name, so nothing is written from an unsafe archive; a second
// walk stops at it. Both walks draw on one budget.
func (a *Archiver) Extract(ctx context.Context, path, entry string, w io.Writer) error {
	return a.open(ctx, path, func(src *source) error {
		target := -1
		if err := src.walk(ctx, func(i int, e Entry, _ io.Reader) error {
			if e.Name == entry {
				target = i
			}
			return nil
		}); err != nil {
			return err
		}
		if target < 0 {
			return fmt.Errorf("%w: no entry %q", expect.ErrNotMet, entry)
		}
		return src.walk(ctx, func(i int, e Entry, content io.Reader) error {
			if i != target {
				return nil
			}
			if _, err := src.copy(w, e, content); err != nil {
				return err
			}
			return errStop
		})
	})
}

// onFiles runs use on the archive's file entries, found in one walk. An entry's content
// is read, once, only when a row's glob matches it and the row checks its size or
// digest.
func (a *Archiver) onFiles(ctx context.Context, path string, rows []service.Entry, use func(*catalogue) error) error {
	return a.open(ctx, path, func(src *source) error {
		c := &catalogue{index: map[string]int{}}
		if err := src.walk(ctx, func(_ int, e Entry, content io.Reader) error {
			f, err := src.record(e, content, rows)
			if err == nil {
				c.add(f)
			}
			return err
		}); err != nil {
			return err
		}
		return use(c)
	})
}

// open runs use on the archive at path in its detected format. One call to use, every
// walk it makes included, draws on one budget of extracted bytes.
func (a *Archiver) open(ctx context.Context, path string, use func(*source) error) error {
	f, err := os.Open(path) //nolint:gosec // a scenario file, named by the toolkit
	if err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	defer func() { _ = f.Close() }()
	src, err := a.detect(ctx, f)
	if err == nil {
		err = use(src)
	}
	if err != nil {
		return fmt.Errorf("archive: %s: %w", path, err)
	}
	return nil
}

func (a *Archiver) detect(ctx context.Context, f *os.File) (*source, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	head := make([]byte, HeadSize)
	n, err := f.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w", err)
	}
	format, ok := a.format(ctx, head[:n], f, info.Size())
	if !ok {
		names := make([]string, len(a.formats))
		for j, format := range a.formats {
			names[j] = format.Name()
		}
		return nil, fmt.Errorf("%w (%s)", errUnsupported, strings.Join(names, ", "))
	}
	return &source{
		r: f, size: info.Size(), format: format, maxEntries: a.limits.MaxEntries,
		budget: NewBudget(int64(a.limits.MaxExtractedSize)),
	}, nil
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

// source is an archive in its format, and what one call has read of it.
type source struct {
	r          io.ReaderAt
	size       int64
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
			return fmt.Errorf("%w", err)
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

// record is the facts of a file entry the rows ask for: its size as read when a row
// checks its content, and its digest when a row checks that.
func (s *source) record(e Entry, content io.Reader, rows []service.Entry) (file, error) {
	f := file{name: e.Name}
	read, digest := false, false
	for _, row := range rows {
		if row.Glob.Match(e.Name) {
			read = read || row.Size != nil || row.SHA256 != ""
			digest = digest || row.SHA256 != ""
		}
	}
	if !read {
		return f, nil
	}
	h := sha256.New()
	w := io.Discard
	if digest {
		w = h
	}
	n, err := s.copy(w, e, content)
	if err != nil {
		return file{}, err
	}
	f.size = n
	if digest {
		f.sha256 = hex.EncodeToString(h.Sum(nil))
	}
	return f, nil
}

func (s *source) copy(w io.Writer, e Entry, content io.Reader) (int64, error) {
	if s.budget != nil {
		content = &capped{r: content, left: &s.budget.read}
	}
	n, err := io.Copy(w, content)
	if err != nil {
		return n, fmt.Errorf("%s: %w", e.Name, err)
	}
	return n, nil
}

// file is a file entry, with the facts of its content a row asked for.
type file struct {
	name   string
	size   int64
	sha256 string
}

// catalogue is an archive's file entries; of two entries of one name, the last wins.
type catalogue struct {
	files []file
	index map[string]int
}

func (c *catalogue) add(f file) {
	if i, ok := c.index[f.name]; ok {
		c.files[i] = f
		return
	}
	c.index[f.name] = len(c.files)
	c.files = append(c.files, f)
}

// matching is the first file entry e matches, nil for none.
func (c *catalogue) matching(e service.Entry) *file {
	for i := range c.files {
		if matches(e, c.files[i]) {
			return &c.files[i]
		}
	}
	return nil
}

func (c *catalogue) shouldContain(entries []service.Entry) error {
	var errs []error
	for _, e := range entries {
		if c.matching(e) == nil {
			errs = append(errs, fmt.Errorf("%w: no file entry matches %s", expect.ErrNotMet, describe(e)))
		}
	}
	return errors.Join(errs...)
}

func (c *catalogue) shouldNotContain(entries []service.Entry) error {
	var errs []error
	for _, e := range entries {
		if f := c.matching(e); f != nil {
			errs = append(errs, fmt.Errorf("%w: the file entry %q matches %s", expect.ErrNotMet, f.name, describe(e)))
		}
	}
	return errors.Join(errs...)
}

func (c *catalogue) everyFileMatched(entries []service.Entry) error {
	var errs []error
	for _, f := range c.files {
		if !slices.ContainsFunc(entries, func(e service.Entry) bool { return matches(e, f) }) {
			errs = append(errs, fmt.Errorf("%w: the file entry %q matches no row", expect.ErrNotMet, f.name))
		}
	}
	return errors.Join(errs...)
}

// matches relies on record having read f whenever e's glob matches it and e checks its
// content.
func matches(e service.Entry, f file) bool {
	return e.Glob.Match(f.name) &&
		(e.Size == nil || int64(*e.Size) == f.size) &&
		(e.SHA256 == "" || e.SHA256 == f.sha256)
}

func describe(e service.Entry) string {
	s := fmt.Sprintf("%q", e.Glob.String())
	if e.Size != nil {
		s += fmt.Sprintf(" of %d bytes", int64(*e.Size))
	}
	if e.SHA256 != "" {
		s += " with sha256 " + e.SHA256
	}
	return s
}

// Budget is the bytes one operation may still extract, shared by every walk it makes.
// A nil Budget is no limit.
type Budget struct {
	// inflated is what formats may still inflate through Limit.
	inflated int64
	// read is what the engine may still read of the entries. It is counted apart from
	// inflated: most of these bytes were inflated already, but a format can also make up
	// bytes it never inflates, as a tar's sparse holes.
	read int64
}

// NewBudget is a budget of n bytes; n of zero or less is no limit.
func NewBudget(n int64) *Budget {
	if n <= 0 {
		return nil
	}
	return &Budget{inflated: n, read: n}
}

// Limit is r drawing on the budget, failing once it is spent or ctx is done, so a
// cancelled step also stops what a format inflates and skips.
func Limit(ctx context.Context, r io.Reader, b *Budget) io.Reader {
	r = &live{ctx: ctx, r: r}
	if b == nil {
		return r
	}
	return &capped{r: r, left: &b.inflated}
}

// live fails once ctx is done, checked before each read.
type live struct {
	ctx context.Context
	r   io.Reader
}

func (l *live) Read(p []byte) (int, error) {
	if err := l.ctx.Err(); err != nil {
		return 0, fmt.Errorf("%w", err)
	}
	return l.r.Read(p) //nolint:wrapcheck // io.Copy relies on io.EOF unwrapped
}

// capped fails once more than left bytes are read, so the limit holds whatever the
// header declares.
type capped struct {
	r    io.Reader
	left *int64
}

func (c *capped) Read(p []byte) (int, error) {
	if int64(len(p)) > *c.left+1 {
		p = p[:*c.left+1]
	}
	n, err := c.r.Read(p)
	if int64(n) > *c.left {
		*c.left = 0
		return 0, errTooLarge
	}
	*c.left -= int64(n)
	return n, err //nolint:wrapcheck // io.Copy relies on io.EOF unwrapped
}
