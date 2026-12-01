package discovery

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/raitonbl/sauron/cli/internal/service"
)

func TestDiscoveryServiceDiscoverOnFs(t *testing.T) {
	files := map[string]string{
		"smoke/b.feature":      minimal,
		"smoke/a.feature":      minimal,
		"smoke/README.md":      "ignored",
		"smoke/c.gherkin":      "ignored: not a .feature file",
		"smoke/ch1/d.feature":  "ignored: in a subdirectory",
		"other/single.feature": minimal,
		"other/notes.txt":      "not a feature",
		"empty/ch1/x.feature":  "ignored: in a subdirectory",
	}
	tests := []struct {
		name    string
		setup   func(t *testing.T, dir string)
		path    string
		want    []service.FeatureSource
		wantErr error
	}{
		{
			name: "a collection: the feature files directly inside it, sorted",
			path: "smoke",
			want: []service.FeatureSource{{Path: "smoke/a.feature", Collection: "smoke"}, {Path: "smoke/b.feature", Collection: "smoke"}},
		},
		{name: "a collection given with a trailing slash", path: "smoke/", want: []service.FeatureSource{{Path: "smoke/a.feature", Collection: "smoke"}, {Path: "smoke/b.feature", Collection: "smoke"}}},
		{name: "a feature file given directly", path: "other/single.feature", want: []service.FeatureSource{{Path: "other/single.feature"}}},
		{name: "a collection with feature files only in subdirectories", path: "empty", wantErr: errEmptyCollection},
		{name: "a file with another extension", path: "other/notes.txt", wantErr: errNotFeature},
		{name: "a .gherkin file", path: "smoke/c.gherkin", wantErr: errNotFeature},
		{name: "a missing path", path: "absent", wantErr: fs.ErrNotExist},
		{name: "an unreadable collection", setup: func(t *testing.T, dir string) { unreadable(t, filepath.Join(dir, "smoke")) }, path: "smoke", wantErr: fs.ErrPermission},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, files)
			if tt.setup != nil {
				tt.setup(t, dir)
			}
			want := make([]service.FeatureSource, 0, len(tt.want))
			for _, src := range tt.want {
				src.Path = filepath.Join(dir, src.Path)
				want = append(want, src)
			}

			// Act
			got, err := (&discoveryService{}).discover(nil, dir+string(os.PathSeparator)+tt.path)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				if errors.Is(tt.wantErr, errEmptyCollection) {
					assert.ErrorContains(t, err, "discovery: collection holds no feature file")
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

// The work directory holds features/a.feature and shared/b.feature; outside holds c.feature.
func TestDiscoveryServiceDiscoverThroughARoot(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, workDirectory, outside string)
		path    string
		wantErr string
	}{
		{name: "a collection of plain files", path: "features"},
		{
			name: "a feature file symlink inside the work directory",
			arrange: func(t *testing.T, workDirectory, _ string) {
				require.NoError(t, os.Symlink("../shared/b.feature", filepath.Join(workDirectory, "features", "b.feature")))
			},
			path: "features",
		},
		{
			name: "a feature file symlink through a nested directory symlink inside the work directory",
			arrange: func(t *testing.T, workDirectory, _ string) {
				require.NoError(t, os.Symlink("shared", filepath.Join(workDirectory, "linked")))
				require.NoError(t, os.Symlink("../linked/b.feature", filepath.Join(workDirectory, "features", "b.feature")))
			},
			path: "features",
		},
		{
			name: "a feature file symlink outside the work directory",
			arrange: func(t *testing.T, workDirectory, outside string) {
				require.NoError(t, os.Symlink(filepath.Join(outside, "c.feature"), filepath.Join(workDirectory, "features", "c.feature")))
			},
			path: "features", wantErr: "path escapes from parent",
		},
		{
			name: "a feature file symlink through a nested directory symlink outside the work directory",
			arrange: func(t *testing.T, workDirectory, outside string) {
				require.NoError(t, os.Symlink(outside, filepath.Join(workDirectory, "linked")))
				require.NoError(t, os.Symlink("../linked/c.feature", filepath.Join(workDirectory, "features", "c.feature")))
			},
			path: "features", wantErr: "path escapes from parent",
		},
		{
			name: "a collection symlink outside the work directory",
			arrange: func(t *testing.T, workDirectory, outside string) {
				require.NoError(t, os.Symlink(outside, filepath.Join(workDirectory, "escape")))
			},
			path: "escape", wantErr: "path escapes from parent",
		},
		{name: "a path outside the work directory", path: "..", wantErr: "is outside"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			workDirectory := writeFiles(t, map[string]string{"features/a.feature": minimal, "shared/b.feature": minimal})
			outside := writeFiles(t, map[string]string{"c.feature": minimal})
			if tt.arrange != nil {
				tt.arrange(t, workDirectory, outside)
			}
			root, err := os.OpenRoot(workDirectory)
			require.NoError(t, err)
			t.Cleanup(func() { _ = root.Close() })
			parser := &featureParser{tracer: noop.NewTracerProvider().Tracer("")}

			// Act
			sources, err := (&discoveryService{}).discover(root, filepath.Join(workDirectory, tt.path))
			for _, src := range sources {
				err = errors.Join(err, func() error { _, err := parser.Parse(t.Context(), src); return err }())
			}

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.NotEmpty(t, sources)
		})
	}
}

// The command line reads any path: a symlink leaving the directory is followed.
func TestDiscoveryServiceDiscoverWithNoRootFollowsAnySymlink(t *testing.T) {
	// Arrange
	dir := writeFiles(t, map[string]string{"features/a.feature": minimal})
	outside := writeFiles(t, map[string]string{"c.feature": minimal})
	require.NoError(t, os.Symlink(filepath.Join(outside, "c.feature"), filepath.Join(dir, "features", "c.feature")))
	parser := &featureParser{tracer: noop.NewTracerProvider().Tracer("")}

	// Act
	sources, err := (&discoveryService{}).discover(nil, filepath.Join(dir, "features"))

	// Assert
	require.NoError(t, err)
	require.Len(t, sources, 2)
	for _, src := range sources {
		_, err := parser.Parse(t.Context(), src)
		assert.NoError(t, err, src.Path)
	}
}

func TestDiscoveryServiceDiscoverSpan(t *testing.T) {
	tests := []struct {
		name         string
		path         string
		wantFeatures int
		wantStatus   codes.Code
	}{
		{name: "the path and the feature files found", path: "a.feature", wantFeatures: 1, wantStatus: codes.Unset},
		{name: "a path that does not exist", path: "missing.feature", wantStatus: codes.Error},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			recorder := tracetest.NewSpanRecorder()
			tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
			path := filepath.Join(writeFiles(t, map[string]string{"a.feature": "Feature: f\n"}), tt.path)

			// Act
			_, _ = newDiscoveryService(tp.Tracer("")).Discover(t.Context(), nil, path)

			// Assert
			spans := recorder.Ended()
			require.Len(t, spans, 1)
			assert.Equal(t, "discover", spans[0].Name())
			assert.Equal(t, tt.wantStatus, spans[0].Status().Code)
			assert.Contains(t, spans[0].Attributes(), attribute.String("sauron.path", path))
			assert.Contains(t, spans[0].Attributes(), attribute.Int("sauron.number_of_features", tt.wantFeatures))
		})
	}
}
