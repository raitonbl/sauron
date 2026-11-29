package archive

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/expect"
)

// catalogue is the archive's file entries in one walk, with the facts of each the rows ask for.
func (s *source) catalogue(ctx context.Context, rows []service.Entry) (*catalogue, error) {
	c := &catalogue{index: map[string]int{}}
	if err := s.walk(ctx, func(i int, e Entry, content io.Reader) error {
		f, err := s.record(e, content, rows)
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
	h := service.AlgorithmSHA256.New()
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

type file struct {
	name    string
	ordinal int
	size    int64
	sha256  string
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

func (c *catalogue) matching(e service.Entry) *file {
	for i := range c.files {
		if c.matches(e, c.files[i]) {
			return &c.files[i]
		}
	}
	return nil
}

func (c *catalogue) shouldContain(entries []service.Entry) error {
	var errs []error
	for _, e := range entries {
		if c.matching(e) == nil {
			errs = append(errs, fmt.Errorf("%w: no file entry matches %s", expect.ErrNotMet, c.describe(e)))
		}
	}
	return errors.Join(errs...)
}

func (c *catalogue) shouldNotContain(entries []service.Entry) error {
	var errs []error
	for _, e := range entries {
		if f := c.matching(e); f != nil {
			errs = append(errs, fmt.Errorf("%w: the file entry %q matches %s", expect.ErrNotMet, f.name, c.describe(e)))
		}
	}
	return errors.Join(errs...)
}

func (c *catalogue) everyFileMatched(entries []service.Entry) error {
	var errs []error
	for _, f := range c.files {
		if !slices.ContainsFunc(entries, func(e service.Entry) bool { return c.matches(e, f) }) {
			errs = append(errs, fmt.Errorf("%w: the file entry %q matches no row", expect.ErrNotMet, f.name))
		}
	}
	return errors.Join(errs...)
}

// matches relies on record having read f whenever e's glob matches it and e checks its
// content.
func (c *catalogue) matches(e service.Entry, f file) bool {
	return e.Glob.Match(f.name) &&
		(e.Size == nil || int64(*e.Size) == f.size) &&
		(e.SHA256 == "" || e.SHA256 == f.sha256)
}

func (c *catalogue) describe(e service.Entry) string {
	s := fmt.Sprintf("%q", e.Glob.String())
	if e.Size != nil {
		s += fmt.Sprintf(" of %d bytes", int64(*e.Size))
	}
	if e.SHA256 != "" {
		s += " with sha256 " + e.SHA256
	}
	return s
}
