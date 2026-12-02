// Package discovery finds and parses the feature files of a run.
package discovery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

const featureExtension = ".feature"

var (
	errNotFeature      = errors.New("discovery: not a feature file")
	errEmptyCollection = errors.New("discovery: collection holds no feature file")
)

type discoveryService struct {
	tracer trace.Tracer
}

func newDiscoveryService(tracer trace.Tracer) service.DiscoveryService {
	return &discoveryService{tracer: tracer}
}

func (d *discoveryService) Discover(ctx context.Context, root *os.Root, path string) (sources []model.FeatureSource, err error) {
	_, span := d.tracer.Start(
		ctx, "discover", trace.WithAttributes(attribute.String("sauron.path", path)),
	)
	defer func() {
		span.SetAttributes(attribute.Int("sauron.number_of_features", len(sources)))
		telemetry.End(span, err)
	}()
	return d.discover(root, path)
}

func (d *discoveryService) discover(root *os.Root, path string) ([]model.FeatureSource, error) {
	path = filepath.Clean(path)
	name, stat, readDir := path, os.Stat, os.ReadDir
	if root != nil {
		rel, err := filepath.Rel(root.Name(), path)
		if err != nil || !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("discovery: %s is outside %s", path, root.Name())
		}
		name, stat = rel, root.Stat
		readDir = func(name string) ([]fs.DirEntry, error) { return fs.ReadDir(root.FS(), filepath.ToSlash(name)) }
	}
	info, err := stat(name)
	if err != nil {
		return nil, fmt.Errorf("discovery: %w", err)
	}
	if info.IsDir() {
		entries, err := readDir(name)
		if err != nil {
			return nil, fmt.Errorf("discovery: read collection %s: %w", path, err)
		}
		return d.discoverCollection(root, path, entries)
	}
	if !d.isFeature(path) {
		return nil, fmt.Errorf("%w: %s (expected *%s)", errNotFeature, path, featureExtension)
	}
	return []model.FeatureSource{{Path: path, Root: root}}, nil
}

// Does not read subdirectories.
func (d *discoveryService) discoverCollection(root *os.Root, dir string, entries []fs.DirEntry) ([]model.FeatureSource, error) {
	collection := filepath.Base(dir)
	var sources []model.FeatureSource
	for _, entry := range entries {
		if !entry.IsDir() && d.isFeature(entry.Name()) {
			sources = append(sources, model.FeatureSource{Path: filepath.Join(dir, entry.Name()), Project: collection, Root: root})
		}
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf("%w: %s", errEmptyCollection, dir)
	}
	slices.SortFunc(sources, func(a, b model.FeatureSource) int { return cmp.Compare(a.Path, b.Path) })
	return sources, nil
}

func (d *discoveryService) isFeature(path string) bool {
	return filepath.Ext(path) == featureExtension
}
