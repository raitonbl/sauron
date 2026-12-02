// Package discovery finds and parses the feature files of a run.
package discovery

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

const featureExtension = ".feature"

var errEmptyProject = errors.New("discovery: the project holds no feature file")

type discoveryService struct {
	tracer trace.Tracer
}

func newDiscoveryService(tracer trace.Tracer) service.DiscoveryService {
	return &discoveryService{tracer: tracer}
}

func (d *discoveryService) Discover(ctx context.Context, src *service.ProjectSource) (sources []model.FeatureSource, err error) {
	_, span := d.tracer.Start(
		ctx, "discover", trace.WithAttributes(attribute.String("sauron.path", src.Path)),
	)
	defer func() {
		span.SetAttributes(attribute.Int("sauron.number_of_features", len(sources)))
		telemetry.End(span, err)
	}()
	return d.discover(src)
}

// Does not read subdirectories. fs.ReadDir sorts by name.
func (d *discoveryService) discover(src *service.ProjectSource) ([]model.FeatureSource, error) {
	entries, err := fs.ReadDir(src.Root.FS(), ".")
	if err != nil {
		return nil, fmt.Errorf("discovery: read project %s: %w", src.Path, err)
	}
	var sources []model.FeatureSource
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == featureExtension {
			sources = append(sources, model.FeatureSource{Path: filepath.Join(src.Path, entry.Name()), Project: src.Name, Root: src.Root})
		}
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf("%w: %s", errEmptyProject, src.Path)
	}
	return sources, nil
}
