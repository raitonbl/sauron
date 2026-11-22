package wire

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

func TestFiles(t *testing.T) {
	tests := []struct {
		name        string
		files       *Files
		act         func(f *Files) error
		wantErr     error
		wantFiles   map[string]string
		wantChanges []FileChange
	}{
		{
			name:        "a file set is resolved in the folder and recorded",
			files:       NewFiles("/tmp/s", nil),
			act:         func(f *Files) error { return f.SetFile("report", "out/report.json") },
			wantFiles:   map[string]string{"report": "/tmp/s/out/report.json"},
			wantChanges: []FileChange{{Name: "report", Path: "/tmp/s/out/report.json", Action: ActionSet}},
		},
		{
			name:        "a file unset is removed and recorded",
			files:       NewFiles("/tmp/s", map[string]string{"report": "/tmp/s/report.json"}),
			act:         func(f *Files) error { return f.UnsetFile("report") },
			wantFiles:   map[string]string{},
			wantChanges: []FileChange{{Name: "report", Action: ActionUnset}},
		},
		{
			name:      "a file outside the folder is refused",
			files:     NewFiles("/tmp/s", nil),
			act:       func(f *Files) error { return f.SetFile("report", "/etc/passwd") },
			wantErr:   step.ErrOutsideDir,
			wantFiles: map[string]string{},
		},
		{
			name:      "nil files refuse a set",
			act:       func(f *Files) error { return f.SetFile("report", "report.json") },
			wantErr:   errNoFiles,
			wantFiles: map[string]string{},
		},
		{
			name:      "nil files refuse an unset",
			act:       func(f *Files) error { return f.UnsetFile("report") },
			wantErr:   errNoFiles,
			wantFiles: map[string]string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := tt.act(tt.files)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.wantFiles, tt.files.Files())
			assert.Equal(t, tt.wantChanges, tt.files.changes())
		})
	}
}

func TestFilesGetFile(t *testing.T) {
	files := NewFiles("/tmp/s", map[string]string{"report": "/tmp/s/report.json"})
	tests := []struct {
		name    string
		files   *Files
		file    string
		want    string
		wantErr error
	}{
		{name: "a file set", files: files, file: "report", want: "/tmp/s/report.json"},
		{name: "a file not set", files: files, file: "log", wantErr: step.ErrNoFile},
		{name: "nil files have none", file: "report", wantErr: step.ErrNoFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := tt.files.GetFile(tt.file)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFilesDir(t *testing.T) {
	assert.Equal(t, "/tmp/s", NewFiles("/tmp/s", nil).Dir())
	assert.Empty(t, (*Files)(nil).Dir())
}
