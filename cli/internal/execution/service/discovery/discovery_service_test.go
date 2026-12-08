package discovery

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

func TestDiscoveryServiceDiscover(t *testing.T) {
	files := map[string]string{
		"smoke/b.feature":          minimal,
		"smoke/a.feature":          minimal,
		"smoke/README.md":          "ignored",
		"smoke/c.gherkin":          "ignored: not a .feature file",
		"smoke/ch1/d.feature":      minimal,
		"smoke/a/z.feature":        minimal,
		"smoke/ch1/deep/e.feature": "ignored: two levels down",
		"smoke/.hidden/h.feature":  "ignored: in a hidden folder",
		"only/ch1/x.feature":       minimal,
		"empty/ch1/deep/x.feature": "ignored: two levels down",
	}
	tests := []struct {
		name    string
		setup   func(t *testing.T, dir string)
		folder  string
		project model.Project
		// Each one's Name, joined to the project's Path.
		want    []string
		wantErr error
	}{
		{
			name:    "the feature files of the project and of its folders one level down, sorted by path, of its name",
			folder:  "smoke",
			project: model.Project{Name: "smoke", Path: "/home/dev/smoke"},
			want:    []string{"a.feature", "a/z.feature", "b.feature", "ch1/d.feature"},
		},
		{
			name: "a linked folder is skipped, even one inside the project",
			setup: func(t *testing.T, dir string) {
				require.NoError(t, os.Symlink("ch1", filepath.Join(dir, "smoke", "linked")))
			},
			folder:  "smoke",
			project: model.Project{Name: "smoke", Path: "/home/dev/smoke"},
			want:    []string{"a.feature", "a/z.feature", "b.feature", "ch1/d.feature"},
		},
		{
			name:    "feature files only in a folder",
			folder:  "only",
			project: model.Project{Name: "only", Path: "/home/dev/only"},
			want:    []string{"ch1/x.feature"},
		},
		{
			name:    "a sub-path read through its own root: the paths follow the project's path",
			folder:  "smoke",
			project: model.Project{Name: "repo", Path: "/home/dev/.sauron/projects/repo"},
			want:    []string{"a.feature", "a/z.feature", "b.feature", "ch1/d.feature"},
		},
		{
			name:    "a feature file run on its own: no project name",
			folder:  "smoke",
			project: model.Project{Path: "/home/dev/smoke"},
			want:    []string{"a.feature", "a/z.feature", "b.feature", "ch1/d.feature"},
		},
		{name: "feature files only two levels down", folder: "empty", project: model.Project{Name: "empty", Path: "empty"}, wantErr: errEmptyProject},
		{
			name:    "an unreadable project",
			setup:   func(t *testing.T, dir string) { unreadable(t, filepath.Join(dir, "smoke")) },
			folder:  "smoke",
			project: model.Project{Name: "smoke", Path: "smoke"},
			wantErr: fs.ErrPermission,
		},
		{
			name:    "an unreadable folder of the project is skipped",
			setup:   func(t *testing.T, dir string) { unreadable(t, filepath.Join(dir, "smoke", "ch1")) },
			folder:  "smoke",
			project: model.Project{Name: "smoke", Path: "smoke"},
			want:    []string{"a.feature", "a/z.feature", "b.feature"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, files)
			root, err := os.OpenRoot(filepath.Join(dir, tt.folder))
			require.NoError(t, err)
			t.Cleanup(func() { _ = root.Close() })
			if tt.setup != nil {
				tt.setup(t, dir)
			}
			src := service.NewProjectSource(tt.project, root, nil)
			want := make([]model.FeatureSource, 0, len(tt.want))
			for _, name := range tt.want {
				dir := strings.TrimSuffix(path.Dir(name), ".")
				want = append(want, model.FeatureSource{Path: filepath.Join(tt.project.Path, filepath.FromSlash(name)), Project: tt.project.Name, Dir: dir, Root: root})
			}

			// Act
			got, err := newDiscoveryService(noop.NewTracerProvider().Tracer("")).Discover(t.Context(), src)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				if errors.Is(tt.wantErr, errEmptyProject) {
					assert.ErrorContains(t, err, "discovery: the project holds no feature file")
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

// The project holds a.feature; outside holds c.feature. Every file found is then parsed.
func TestDiscoveryServiceDiscoverReadsOnlyInsideTheRoot(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, project, outside string)
		wantErr string
	}{
		{name: "plain files"},
		{
			name: "a feature file symlink inside the project",
			arrange: func(t *testing.T, project, _ string) {
				require.NoError(t, os.Symlink("a.feature", filepath.Join(project, "b.feature")))
			},
		},
		{
			name: "a feature file symlink outside the project",
			arrange: func(t *testing.T, project, outside string) {
				require.NoError(t, os.Symlink(filepath.Join(outside, "c.feature"), filepath.Join(project, "c.feature")))
			},
			wantErr: "path escapes from parent",
		},
		{
			name: "a feature file symlink through a directory symlink outside the project",
			arrange: func(t *testing.T, project, outside string) {
				require.NoError(t, os.Symlink(outside, filepath.Join(project, "linked")))
				require.NoError(t, os.Symlink("linked/c.feature", filepath.Join(project, "c.feature")))
			},
			wantErr: "path escapes from parent",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			project := writeFiles(t, map[string]string{"a.feature": minimal})
			outside := writeFiles(t, map[string]string{"c.feature": minimal})
			if tt.arrange != nil {
				tt.arrange(t, project, outside)
			}
			root, err := os.OpenRoot(project)
			require.NoError(t, err)
			t.Cleanup(func() { _ = root.Close() })
			src := service.NewProjectSource(model.Project{Name: "p", Path: project}, root, nil)
			parser := &featureParser{tracer: noop.NewTracerProvider().Tracer("")}

			// Act
			sources, err := (&discoveryService{tracer: noop.NewTracerProvider().Tracer("")}).Discover(t.Context(), src)
			for _, s := range sources {
				err = errors.Join(err, func() error { _, err := parser.Parse(t.Context(), s); return err }())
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

func TestDiscoveryServiceDiscoverSpan(t *testing.T) {
	tests := []struct {
		name         string
		files        map[string]string
		wantFeatures int
		wantStatus   codes.Code
	}{
		{name: "the path and the feature files found", files: map[string]string{"a.feature": "Feature: f\n"}, wantFeatures: 1, wantStatus: codes.Unset},
		{name: "a project with no feature file", files: map[string]string{"notes.txt": ""}, wantStatus: codes.Error},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			recorder := tracetest.NewSpanRecorder()
			tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
			dir := writeFiles(t, tt.files)
			root, err := os.OpenRoot(dir)
			require.NoError(t, err)
			t.Cleanup(func() { _ = root.Close() })

			// Act
			_, _ = newDiscoveryService(tp.Tracer("")).Discover(t.Context(), service.NewProjectSource(model.Project{Path: dir}, root, nil))

			// Assert
			spans := recorder.Ended()
			require.Len(t, spans, 1)
			assert.Equal(t, "discover", spans[0].Name())
			assert.Equal(t, tt.wantStatus, spans[0].Status().Code)
			assert.Contains(t, spans[0].Attributes(), attribute.String("sauron.path", dir))
			assert.Contains(t, spans[0].Attributes(), attribute.Int("sauron.number_of_features", tt.wantFeatures))
		})
	}
}
