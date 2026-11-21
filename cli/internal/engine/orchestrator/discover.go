package orchestrator

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/spf13/afero"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/delfimarime/hecate/cli/internal/engine/language"
)

const tracerName = "github.com/delfimarime/hecate/cli/internal/engine/orchestrator"

var (
	// ErrNotFeature marks a file given directly whose extension is not a feature file's.
	ErrNotFeature = errors.New("orchestrator: not a feature file")
	// ErrEmptyBook marks a book that holds no feature file.
	ErrEmptyBook = errors.New("orchestrator: book holds no feature file")
)

// Unit is one unit of test: a book, which passes or fails as a whole, or a feature
// file given directly, which is a unit on its own.
type Unit struct {
	// Book is the book's name, its directory's base name; empty for a feature file
	// given directly.
	Book string
	// Path is the book's directory or the feature file, as given.
	Path string
	// Sources are the unit's feature files, sorted by path.
	Sources []language.Source
}

// IsBook tells whether the unit is a book rather than a feature file given directly.
func (u Unit) IsBook() bool {
	return u.Book != ""
}

// Discovery resolves the paths a user gives into units of test. The orchestrator runs
// what it finds; a use case that only reads the units, such as validate, calls it too.
type Discovery interface {
	Discover(ctx context.Context, paths []string) ([]Unit, error)
}

type discovery struct {
	fs afero.Fs
	tp trace.TracerProvider
}

// NewDiscovery returns the Discovery that reads books and feature files from fs.
func NewDiscovery(fs afero.Fs, tp trace.TracerProvider) Discovery {
	return &discovery{fs: fs, tp: tp}
}

// Discover resolves the paths into units of test, in the order given.
//
// A path is either a feature file, which must have one of language.Extensions and is a unit on
// its own, or a book: a directory whose feature files at its root and directly inside
// each immediate subdirectory form one unit. Deeper directories are not searched.
//
// A file reached twice, as when a book and one of its features are both given, is
// kept in the first unit only. It records one span under ctx's.
func (d *discovery) Discover(ctx context.Context, paths []string) (units []Unit, err error) {
	_, span := d.tp.Tracer(tracerName).Start(ctx, "discover", trace.WithAttributes(attribute.StringSlice("hecate.paths", paths)))
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.SetAttributes(attribute.Int("hecate.units", len(units)))
		span.End()
	}()
	seen := map[string]bool{}
	units = make([]Unit, 0, len(paths))
	for _, p := range paths {
		unit, err := d.discover(filepath.Clean(p))
		if err != nil {
			return nil, err
		}
		unit.Sources = slices.DeleteFunc(unit.Sources, func(s language.Source) bool {
			dup := seen[s.Path]
			seen[s.Path] = true
			return dup
		})
		if len(unit.Sources) > 0 {
			units = append(units, unit)
		}
	}
	return units, nil
}

func (d *discovery) discover(path string) (Unit, error) {
	info, err := d.fs.Stat(path)
	if err != nil {
		return Unit{}, fmt.Errorf("orchestrator: %w", err)
	}
	if info.IsDir() {
		return d.discoverBook(path)
	}
	if !isFeature(path) {
		return Unit{}, fmt.Errorf("%w: %s (expected %v)", ErrNotFeature, path, language.Extensions)
	}
	return Unit{Path: path, Sources: []language.Source{{Path: path, Rel: filepath.Base(path)}}}, nil
}

func (d *discovery) discoverBook(dir string) (Unit, error) {
	unit := Unit{Book: filepath.Base(dir), Path: dir}
	sources, subdirs, err := d.level(unit, "")
	if err != nil {
		return Unit{}, err
	}
	for _, sub := range subdirs {
		more, _, err := d.level(unit, sub)
		if err != nil {
			return Unit{}, err
		}
		sources = append(sources, more...)
	}
	if len(sources) == 0 {
		return Unit{}, fmt.Errorf("%w: %s", ErrEmptyBook, dir)
	}
	slices.SortFunc(sources, func(a, b language.Source) int { return cmp.Compare(a.Path, b.Path) })
	unit.Sources = sources
	return unit, nil
}

// level lists one level of a book: the feature files directly inside <book>/<rel> and
// the names of its subdirectories.
func (d *discovery) level(book Unit, rel string) ([]language.Source, []string, error) {
	entries, err := afero.ReadDir(d.fs, filepath.Join(book.Path, rel))
	if err != nil {
		return nil, nil, fmt.Errorf("orchestrator: read book %s: %w", book.Path, err)
	}
	var (
		sources []language.Source
		subdirs []string
	)
	for _, entry := range entries {
		switch {
		case entry.IsDir():
			subdirs = append(subdirs, entry.Name())
		case isFeature(entry.Name()):
			name := filepath.Join(rel, entry.Name())
			sources = append(sources, language.Source{Path: filepath.Join(book.Path, name), Book: book.Book, Rel: name})
		}
	}
	return sources, subdirs, nil
}

func isFeature(path string) bool {
	return slices.Contains(language.Extensions, filepath.Ext(path))
}
