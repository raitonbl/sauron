package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/spf13/afero"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
)

// featureExtension is the file extension of a feature file.
const featureExtension = ".feature"

var (
	// errNotFeature marks a file given directly whose extension is not a feature file's.
	errNotFeature = errors.New("discovery: not a feature file")
	// errEmptyBook marks a book that holds no feature file.
	errEmptyBook = errors.New("discovery: book holds no feature file")
)

type discoveryService struct {
	fs     afero.Fs
	tracer trace.Tracer
}

// newDiscoveryService returns the DiscoveryService that reads books and feature files from fs.
func newDiscoveryService(fs afero.Fs, tracer trace.Tracer) DiscoveryService {
	return &discoveryService{fs: fs, tracer: tracer}
}

func (d *discoveryService) Discover(ctx context.Context, path string) (sources []Source, err error) {
	_, span := d.tracer.Start(
		ctx, "discover", trace.WithAttributes(attribute.String("sauron.path", path)),
	)
	defer func() {
		span.SetAttributes(attribute.Int("sauron.number_of_features", len(sources)))
		telemetry.End(span, err)
	}()
	return d.discover(d.fs, path)
}

// discover resolves path on fs: a feature file is itself, a book its feature files.
func (d *discoveryService) discover(fs afero.Fs, path string) ([]Source, error) {
	path = filepath.Clean(path)
	info, err := fs.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("discovery: %w", err)
	}
	if info.IsDir() {
		return d.discoverBook(fs, path)
	}
	if !d.isFeature(path) {
		return nil, fmt.Errorf("%w: %s (expected *%s)", errNotFeature, path, featureExtension)
	}
	return []Source{{Path: path}}, nil
}

// discoverBook lists the feature files directly inside dir on fs, sorted by path; its
// subdirectories are not read.
func (d *discoveryService) discoverBook(fs afero.Fs, dir string) ([]Source, error) {
	entries, err := afero.ReadDir(fs, dir)
	if err != nil {
		return nil, fmt.Errorf("discovery: read book %s: %w", dir, err)
	}
	book := filepath.Base(dir)
	var sources []Source
	for _, entry := range entries {
		if !entry.IsDir() && d.isFeature(entry.Name()) {
			sources = append(sources, Source{Path: filepath.Join(dir, entry.Name()), Book: book})
		}
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf("%w: %s", errEmptyBook, dir)
	}
	slices.SortFunc(sources, func(a, b Source) int { return cmp.Compare(a.Path, b.Path) })
	return sources, nil
}

func (d *discoveryService) isFeature(path string) bool {
	return filepath.Ext(path) == featureExtension
}
