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
			got, err := (&discoveryService{}).discover(dir + string(os.PathSeparator) + tt.path)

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
			_, _ = newDiscoveryService(tp.Tracer("")).Discover(t.Context(), path)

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
