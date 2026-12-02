package archive

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
)

func (s *openedArchive) buildCatalogue(ctx context.Context, rows []service.EntryRow) (*catalogue, error) {
	c := &catalogue{positionByName: map[string]int{}}
	if err := s.walk(ctx, func(i int, e Entry, content io.Reader) error {
		f, err := s.readFileFacts(e, content, rows)
		if err == nil {
			f.ordinal = i
			c.add(f)
		}
		return err
	}); err != nil {
		return nil, err
	}
	return c, nil
}

// size and sha256 are set only when a matching row checks them.
func (s *openedArchive) readFileFacts(e Entry, content io.Reader, rows []service.EntryRow) (fileEntry, error) {
	f := fileEntry{name: e.Name}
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
	h := service.AlgorithmSHA256.New()
	w := io.Discard
	if digest {
		w = h
	}
	n, err := s.copy(w, e, content)
	if err != nil {
		return fileEntry{}, err
	}
	f.size = n
	if digest {
		f.sha256 = hex.EncodeToString(h.Sum(nil))
	}
	return f, nil
}

type fileEntry struct {
	name    string
	ordinal int
	size    int64
	sha256  string
}

// An archive's file entries; of two entries of one name, the last wins.
type catalogue struct {
	files          []fileEntry
	positionByName map[string]int
}

func (c *catalogue) add(f fileEntry) {
	if i, ok := c.positionByName[f.name]; ok {
		c.files[i] = f
		return
	}
	c.positionByName[f.name] = len(c.files)
	c.files = append(c.files, f)
}

func (c *catalogue) matching(e service.EntryRow) *fileEntry {
	for i := range c.files {
		if c.matches(e, c.files[i]) {
			return &c.files[i]
		}
	}
	return nil
}

func (c *catalogue) shouldContain(entries []service.EntryRow) error {
	var errs []error
	for _, e := range entries {
		if c.matching(e) == nil {
			errs = append(errs, &step.MismatchError{Expected: "a file entry that matches " + c.describe(e), Actual: "none", Err: fmt.Errorf("%w: no file entry matches %s", expect.ErrNotMet, c.describe(e))})
		}
	}
	return errors.Join(errs...)
}

func (c *catalogue) shouldNotContain(entries []service.EntryRow) error {
	var errs []error
	for _, e := range entries {
		if f := c.matching(e); f != nil {
			errs = append(errs, &step.MismatchError{Expected: "no file entry that matches " + c.describe(e), Actual: fmt.Sprintf("%q", f.name), Err: fmt.Errorf("%w: the file entry %q matches %s", expect.ErrNotMet, f.name, c.describe(e))})
		}
	}
	return errors.Join(errs...)
}

func (c *catalogue) everyFileMatched(entries []service.EntryRow) error {
	var errs []error
	for _, f := range c.files {
		if !slices.ContainsFunc(entries, func(e service.EntryRow) bool { return c.matches(e, f) }) {
			errs = append(errs, &step.MismatchError{Expected: "only the file entries the table matches", Actual: fmt.Sprintf("%q", f.name), Err: fmt.Errorf("%w: the file entry %q matches no row", expect.ErrNotMet, f.name)})
		}
	}
	return errors.Join(errs...)
}

// Relies on readFileFacts having read f whenever e's glob matches it and e checks its content.
func (c *catalogue) matches(e service.EntryRow, f fileEntry) bool {
	return e.Glob.Match(f.name) &&
		(e.Size == nil || int64(*e.Size) == f.size) &&
		(e.SHA256 == "" || e.SHA256 == f.sha256)
}

func (c *catalogue) describe(e service.EntryRow) string {
	s := fmt.Sprintf("%q", e.Glob.String())
	if e.Size != nil {
		s += fmt.Sprintf(" of %d bytes", int64(*e.Size))
	}
	if e.SHA256 != "" {
		s += " with sha256 " + e.SHA256
	}
	return s
}
