// Package discovery finds and parses the feature files of a run.
package discovery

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

	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/service"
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

func (d *discoveryService) Discover(ctx context.Context, path string) (sources []service.FeatureSource, err error) {
	_, span := d.tracer.Start(
		ctx, "discover", trace.WithAttributes(attribute.String("sauron.path", path)),
	)
	defer func() {
		span.SetAttributes(attribute.Int("sauron.number_of_features", len(sources)))
		telemetry.End(span, err)
	}()
	return d.discover(path)
}

func (d *discoveryService) discover(path string) ([]service.FeatureSource, error) {
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("discovery: %w", err)
	}
	if info.IsDir() {
		return d.discoverCollection(path)
	}
	if !d.isFeature(path) {
		return nil, fmt.Errorf("%w: %s (expected *%s)", errNotFeature, path, featureExtension)
	}
	return []service.FeatureSource{{Path: path}}, nil
}

// Does not read subdirectories.
func (d *discoveryService) discoverCollection(dir string) ([]service.FeatureSource, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("discovery: read collection %s: %w", dir, err)
	}
	collection := filepath.Base(dir)
	var sources []service.FeatureSource
	for _, entry := range entries {
		if !entry.IsDir() && d.isFeature(entry.Name()) {
			sources = append(sources, service.FeatureSource{Path: filepath.Join(dir, entry.Name()), Collection: collection})
		}
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf("%w: %s", errEmptyCollection, dir)
	}
	slices.SortFunc(sources, func(a, b service.FeatureSource) int { return cmp.Compare(a.Path, b.Path) })
	return sources, nil
}

func (d *discoveryService) isFeature(path string) bool {
	return filepath.Ext(path) == featureExtension
}
