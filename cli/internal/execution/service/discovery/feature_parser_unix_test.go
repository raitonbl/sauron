//go:build unix

package discovery

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

func TestFeatureParserDoesNotWaitForAFIFOWriter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pipe.feature")
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	tests := []struct {
		name string
		src  model.FeatureSource
	}{
		{name: "by its path", src: model.FeatureSource{Path: path}},
		{name: "through a root", src: model.FeatureSource{Path: path, Root: root}},
		{name: "through a root, by its name whatever the path's folder", src: model.FeatureSource{Path: filepath.Join("elsewhere", "pipe.feature"), Root: root}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			type parsed struct {
				feature model.FeatureFile
				err     error
			}
			done := make(chan parsed, 1)

			// Act
			go func() {
				f, err := newFeatureParser(noop.NewTracerProvider().Tracer("")).Parse(t.Context(), tt.src)
				done <- parsed{f, err}
			}()

			// Assert
			select {
			case got := <-done:
				require.NoError(t, got.err)
				assert.Empty(t, got.feature.Pickles)
			case <-time.After(5 * time.Second):
				t.Fatal("parsing a FIFO waited for a writer")
			}
		})
	}
}
