package service

import (
	"errors"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestDiscoveryServiceDiscoverOnFs(t *testing.T) {
	errFs := errors.New("i/o error")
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
	unreadable := func(t *testing.T) afero.Fs {
		info, err := newFs(t, files).Stat("smoke")
		require.NoError(t, err)
		fs := &MockBasedFs{}
		fs.On("Stat", "smoke").Return(info, nil).Once()
		fs.On("Open", "smoke").Return(nil, errFs).Once()
		t.Cleanup(func() { fs.AssertExpectations(t) })
		return fs
	}
	tests := []struct {
		name    string
		fs      func(t *testing.T) afero.Fs
		path    string
		want    []Source
		wantErr error
	}{
		{
			name: "a book: the feature files directly inside it, sorted",
			path: "smoke",
			want: []Source{{Path: "smoke/a.feature", Book: "smoke"}, {Path: "smoke/b.feature", Book: "smoke"}},
		},
		{name: "a book given with a trailing slash", path: "smoke/", want: []Source{{Path: "smoke/a.feature", Book: "smoke"}, {Path: "smoke/b.feature", Book: "smoke"}}},
		{name: "a feature file given directly", path: "other/single.feature", want: []Source{{Path: "other/single.feature"}}},
		{name: "a book with feature files only in subdirectories", path: "empty", wantErr: errEmptyBook},
		{name: "a file with another extension", path: "other/notes.txt", wantErr: errNotFeature},
		{name: "a .gherkin file", path: "smoke/c.gherkin", wantErr: errNotFeature},
		{name: "a missing path", path: "absent", wantErr: afero.ErrFileNotFound},
		{name: "an unreadable book", fs: unreadable, path: "smoke", wantErr: errFs},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fs := newFs(t, files)
			if tt.fs != nil {
				fs = tt.fs(t)
			}

			// Act
			got, err := (&discoveryService{}).discover(fs, tt.path)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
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
			fs := afero.NewMemMapFs()
			require.NoError(t, afero.WriteFile(fs, "a.feature", []byte("Feature: f\n"), 0o644))

			// Act
			_, _ = newDiscoveryService(fs, tp.Tracer("")).Discover(t.Context(), tt.path)

			// Assert
			spans := recorder.Ended()
			require.Len(t, spans, 1)
			assert.Equal(t, "discover", spans[0].Name())
			assert.Equal(t, tt.wantStatus, spans[0].Status().Code)
			assert.Contains(t, spans[0].Attributes(), attribute.String("sauron.path", tt.path))
			assert.Contains(t, spans[0].Attributes(), attribute.Int("sauron.number_of_features", tt.wantFeatures))
		})
	}
}
