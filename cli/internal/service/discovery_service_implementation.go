package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
)

const featureExtension = ".feature"

var (
	errNotFeature = errors.New("discovery: not a feature file")
	errEmptyBook  = errors.New("discovery: book holds no feature file")
)

type discoveryService struct {
	tracer trace.Tracer
}

func newDiscoveryService(tracer trace.Tracer) DiscoveryService {
	return &discoveryService{tracer: tracer}
}

func (d *discoveryService) Discover(ctx context.Context, path string) (sources []Source, err error) {
	_, span := d.tracer.Start(
		ctx, "discover", trace.WithAttributes(attribute.String("sauron.path", path)),
	)
	defer func() {
		span.SetAttributes(attribute.Int("sauron.number_of_features", len(sources)))
		telemetry.End(span, err)
	}()
	return d.discover(path)
}

func (d *discoveryService) discover(path string) ([]Source, error) {
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("discovery: %w", err)
	}
	if info.IsDir() {
		return d.discoverBook(path)
	}
	if !d.isFeature(path) {
		return nil, fmt.Errorf("%w: %s (expected *%s)", errNotFeature, path, featureExtension)
	}
	return []Source{{Path: path}}, nil
}

// discoverBook does not read subdirectories.
func (d *discoveryService) discoverBook(dir string) ([]Source, error) {
	entries, err := os.ReadDir(dir)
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
