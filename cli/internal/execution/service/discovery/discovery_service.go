// Package discovery finds and parses the feature files of a run.
package discovery

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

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

// Reads the root and its folders one level down. fs.ReadDir reports a symbolic link as one, never as a folder, so a
// linked folder is skipped; a hidden folder, and one that cannot be read, are skipped too.
func (d *discoveryService) discover(src *service.ProjectSource) ([]model.FeatureSource, error) {
	sources, err := d.featuresIn(src, "")
	if err != nil {
		return nil, err
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf("%w: %s", errEmptyProject, src.Path)
	}
	slices.SortFunc(sources, func(a, b model.FeatureSource) int { return strings.Compare(a.Name(), b.Name()) })
	return sources, nil
}

// dir is "" for the root, whose folders are read too. A folder that cannot be read is skipped.
func (d *discoveryService) featuresIn(src *service.ProjectSource, dir string) ([]model.FeatureSource, error) {
	entries, err := fs.ReadDir(src.Root.FS(), path.Join(".", dir))
	switch {
	case err != nil && dir != "":
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("discovery: read project %s: %w", src.Path, err)
	}
	var sources []model.FeatureSource
	for _, entry := range entries {
		switch {
		case entry.IsDir() && dir == "" && !strings.HasPrefix(entry.Name(), "."):
			found, err := d.featuresIn(src, entry.Name())
			if err != nil {
				return nil, err
			}
			sources = append(sources, found...)
		case !entry.IsDir() && filepath.Ext(entry.Name()) == model.FeatureExtension:
			sources = append(sources, model.FeatureSource{Path: filepath.Join(src.Path, dir, entry.Name()), Project: src.Name, Dir: dir, Root: src.Root})
		}
	}
	return sources, nil
}
