package step

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "scenario")
	tests := []struct {
		name    string
		dir     string
		file    string
		path    string
		want    string
		wantErr error
	}{
		{name: "a relative path is inside the folder", dir: dir, file: "report", path: "out/report.json", want: filepath.Join(dir, "out", "report.json")},
		{name: "an absolute path inside the folder", dir: dir, file: "report", path: filepath.Join(dir, "report.json"), want: filepath.Join(dir, "report.json")},
		{name: "a path is cleaned", dir: dir, file: "report", path: "a/../report.json", want: filepath.Join(dir, "report.json")},
		{name: "a relative path escaping the folder", dir: dir, file: "report", path: "../report.json", wantErr: ErrOutsideDir},
		{name: "an absolute path elsewhere", dir: dir, file: "report", path: filepath.Join(filepath.Dir(dir), "report.json"), wantErr: ErrOutsideDir},
		{name: "a sibling folder sharing the prefix", dir: dir, file: "report", path: dir + "-other/report.json", wantErr: ErrOutsideDir},
		{name: "the folder itself", dir: dir, file: "report", path: dir, wantErr: ErrOutsideDir},
		{name: "no folder", file: "report", path: "report.json", wantErr: ErrOutsideDir},
		{name: "a name that is not a key", dir: dir, file: "my-report", path: "report.json", wantErr: ErrKey},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := ResolveFile(tt.dir, tt.file, tt.path)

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
