// Package zip reads zip archives, a file recognised by its magic bytes, within the
// configuration's limits.
package zip

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
)

var (
	errNotZip         = errors.New("not a zip archive")
	errUnsafeEntry    = errors.New("unsafe entry")
	errTooManyEntries = errors.New("more entries than archive.max_entries")
	errTooLarge       = errors.New("extracts to more than archive.max_extracted_size")
)

// magics are the first bytes of an archive: a first entry's local header, or the end of
// an archive with no entry.
var magics = [][]byte{[]byte("PK\x03\x04"), []byte("PK\x05\x06")}

type Archiver struct {
	limits config.Archive
}

func New(limits config.Archive) *Archiver {
	return &Archiver{limits: limits}
}

func (a *Archiver) ShouldContain(path string, entries []service.Entry) error {
	return a.open(path, func(arc *archive) error { return arc.shouldContain(entries) })
}

func (a *Archiver) ShouldContainExactly(path string, entries []service.Entry) error {
	return a.open(path, func(arc *archive) error {
		if err := arc.shouldContain(entries); err != nil {
			return err
		}
		return arc.everyFileMatched(entries)
	})
}

func (a *Archiver) ShouldNotContain(path string, entries []service.Entry) error {
	return a.open(path, func(arc *archive) error { return arc.shouldNotContain(entries) })
}

func (a *Archiver) ShouldContainEntry(path, entry string) error {
	return a.open(path, func(arc *archive) error {
		_, err := arc.file(entry)
		return err
	})
}

func (a *Archiver) ShouldNotContainEntry(path, entry string) error {
	return a.open(path, func(arc *archive) error {
		if _, err := arc.file(entry); err == nil {
			return fmt.Errorf("%w: has the entry %q", expect.ErrNotMet, entry)
		}
		return nil
	})
}

// Read is the content of the file entry, capped at archive.max_extracted_size.
func (a *Archiver) Read(path, entry string) ([]byte, error) {
	var content bytes.Buffer
	if err := a.Extract(path, entry, &content); err != nil {
		return nil, err
	}
	return content.Bytes(), nil
}

// Extract writes the content of the file entry to w.
func (a *Archiver) Extract(path, entry string, w io.Writer) error {
	return a.open(path, func(arc *archive) error {
		f, err := arc.file(entry)
		if err != nil {
			return err
		}
		_, err = arc.copy(w, f)
		return err
	})
}

// open runs use on the archive at path once every safety rule holds for it. One call to
// use draws on one budget of extracted bytes.
func (a *Archiver) open(path string, use func(*archive) error) error {
	f, err := os.Open(path) //nolint:gosec // a scenario file, named by the toolkit
	if err != nil {
		return fmt.Errorf("zip: %w", err)
	}
	defer func() { _ = f.Close() }()
	arc, err := a.read(f)
	if err == nil {
		err = use(arc)
	}
	if err != nil {
		return fmt.Errorf("zip: %s: %w", path, err)
	}
	return nil
}

func (a *Archiver) read(f *os.File) (*archive, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	magic := make([]byte, 4)
	if _, err := f.ReadAt(magic, 0); err != nil || !slices.ContainsFunc(magics, func(m []byte) bool { return bytes.Equal(m, magic) }) {
		return nil, errNotZip
	}
	r, err := zip.NewReader(f, info.Size())
	// The entries' names are checked below, whatever GODEBUG=zipinsecurepath says.
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, fmt.Errorf("%w", err)
	}
	if a.limits.MaxEntries > 0 && len(r.File) > a.limits.MaxEntries {
		return nil, fmt.Errorf("%w: %d entries, at most %d", errTooManyEntries, len(r.File), a.limits.MaxEntries)
	}
	arc := &archive{left: int64(a.limits.MaxExtractedSize), limited: a.limits.MaxExtractedSize > 0, facts: map[*zip.File]facts{}}
	for _, zf := range r.File {
		if err := checkEntry(zf); err != nil {
			return nil, err
		}
		if !zf.FileInfo().IsDir() {
			arc.files = append(arc.files, zf)
		}
	}
	return arc, nil
}

// checkEntry refuses an entry that could be written outside the folder it is extracted
// to.
func checkEntry(f *zip.File) error {
	if f.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%w: %q is a symbolic link", errUnsafeEntry, f.Name)
	}
	name := strings.ReplaceAll(f.Name, `\`, "/")
	if strings.HasPrefix(name, "/") || (len(name) >= 2 && name[1] == ':') {
		return fmt.Errorf("%w: %q is an absolute path", errUnsafeEntry, f.Name)
	}
	if slices.Contains(strings.Split(name, "/"), "..") {
		return fmt.Errorf("%w: %q leaves its folder", errUnsafeEntry, f.Name)
	}
	return nil
}

// archive is an open archive's file entries, and what one call has read of them.
type archive struct {
	files []*zip.File
	// left is how many bytes the call may still extract, when limited.
	left    int64
	limited bool
	facts   map[*zip.File]facts
}

// facts are what an entry's content was found to be, counted on the bytes read.
type facts struct {
	size   int64
	sha256 string
}

func (a *archive) file(name string) (*zip.File, error) {
	for _, f := range a.files {
		if f.Name == name {
			return f, nil
		}
	}
	return nil, fmt.Errorf("%w: no entry %q", expect.ErrNotMet, name)
}

func (a *archive) copy(w io.Writer, f *zip.File) (int64, error) {
	rc, err := f.Open()
	if err != nil {
		return 0, fmt.Errorf("%s: %w", f.Name, err)
	}
	defer func() { _ = rc.Close() }()
	var r io.Reader = rc
	if a.limited {
		r = &capped{r: rc, left: &a.left}
	}
	n, err := io.Copy(w, r)
	if err != nil {
		return n, fmt.Errorf("%s: %w", f.Name, err)
	}
	return n, nil
}

// factsOf reads f once per call, whatever the number of rows that need it.
func (a *archive) factsOf(f *zip.File) (facts, error) {
	if got, ok := a.facts[f]; ok {
		return got, nil
	}
	h := sha256.New()
	n, err := a.copy(h, f)
	if err != nil {
		return facts{}, err
	}
	got := facts{size: n, sha256: hex.EncodeToString(h.Sum(nil))}
	a.facts[f] = got
	return got, nil
}

// matches reads f only when the glob matches and the row checks its content.
func (a *archive) matches(e service.Entry, f *zip.File) (bool, error) {
	if !e.Glob.Match(f.Name) {
		return false, nil
	}
	if e.Size == nil && e.SHA256 == "" {
		return true, nil
	}
	got, err := a.factsOf(f)
	if err != nil {
		return false, err
	}
	return (e.Size == nil || int64(*e.Size) == got.size) && (e.SHA256 == "" || e.SHA256 == got.sha256), nil
}

// matching is the first file entry e matches, nil for none.
func (a *archive) matching(e service.Entry) (*zip.File, error) {
	for _, f := range a.files {
		ok, err := a.matches(e, f)
		if err != nil {
			return nil, err
		}
		if ok {
			return f, nil
		}
	}
	return nil, nil
}

func (a *archive) shouldContain(entries []service.Entry) error {
	var errs []error
	for _, e := range entries {
		f, err := a.matching(e)
		if err != nil {
			return err
		}
		if f == nil {
			errs = append(errs, fmt.Errorf("%w: no file entry matches %s", expect.ErrNotMet, describe(e)))
		}
	}
	return errors.Join(errs...)
}

func (a *archive) shouldNotContain(entries []service.Entry) error {
	var errs []error
	for _, e := range entries {
		f, err := a.matching(e)
		if err != nil {
			return err
		}
		if f != nil {
			errs = append(errs, fmt.Errorf("%w: the file entry %q matches %s", expect.ErrNotMet, f.Name, describe(e)))
		}
	}
	return errors.Join(errs...)
}

func (a *archive) everyFileMatched(entries []service.Entry) error {
	var errs []error
	for _, f := range a.files {
		matched := false
		for _, e := range entries {
			ok, err := a.matches(e, f)
			if err != nil {
				return err
			}
			if matched = ok; matched {
				break
			}
		}
		if !matched {
			errs = append(errs, fmt.Errorf("%w: the file entry %q matches no row", expect.ErrNotMet, f.Name))
		}
	}
	return errors.Join(errs...)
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
