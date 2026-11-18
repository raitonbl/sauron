package orchestrator

import (
	"errors"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/engine/language"
)

func TestDiscover(t *testing.T) {
	errFs := errors.New("i/o error")
	files := map[string]string{
		"smoke/a.feature":          minimal,
		"smoke/README.md":          "ignored",
		"smoke/ch1/b.gherkin":      minimal,
		"smoke/ch1/deep/c.feature": "ignored: two levels down",
		"smoke/ch2/d.feature":      minimal,
		"other/single.feature":     minimal,
		"other/notes.txt":          "not a feature",
		"empty/ch1/deep/x.feature": "ignored: two levels down",
	}
	// unreadable fails to open the book's directory dir, and reads the rest from files.
	unreadable := func(dir string) func(t *testing.T) afero.Fs {
		return func(t *testing.T) afero.Fs {
			mem := newFs(t, files)
			info, err := mem.Stat("smoke")
			require.NoError(t, err)
			fs := &MockBasedFs{}
			fs.On("Stat", "smoke").Return(info, nil).Once()
			fs.On("Open", dir).Return(nil, errFs).Once()
			if dir != "smoke" {
				root, err := mem.Open("smoke")
				require.NoError(t, err)
				fs.On("Open", "smoke").Return(root, nil).Once()
			}
			t.Cleanup(func() { fs.AssertExpectations(t) })
			return fs
		}
	}
	smoke := Unit{Book: "smoke", Path: "smoke", Sources: []language.Source{
		{Path: "smoke/a.feature", Book: "smoke", Rel: "a.feature"},
		{Path: "smoke/ch1/b.gherkin", Book: "smoke", Rel: "ch1/b.gherkin"},
		{Path: "smoke/ch2/d.feature", Book: "smoke", Rel: "ch2/d.feature"},
	}}
	single := Unit{Path: "other/single.feature", Sources: []language.Source{{Path: "other/single.feature", Rel: "single.feature"}}}
	tests := []struct {
		name    string
		fs      func(t *testing.T) afero.Fs
		paths   []string
		want    []Unit
		wantErr error
	}{
		{name: "book: root and immediate subdirectories, both extensions", paths: []string{"smoke"}, want: []Unit{smoke}},
		{name: "feature file given directly is its own unit", paths: []string{"other/single.feature"}, want: []Unit{single}},
		{name: "units keep the order given", paths: []string{"other/single.feature", "smoke"}, want: []Unit{single, smoke}},
		{name: "a file reached twice stays in its first unit", paths: []string{"smoke", "smoke/a.feature"}, want: []Unit{smoke}},
		{name: "book without feature files at its first two levels", paths: []string{"empty"}, wantErr: ErrEmptyBook},
		{name: "file with another extension", paths: []string{"other/notes.txt"}, wantErr: ErrNotFeature},
		{name: "missing path", paths: []string{"absent"}, wantErr: afero.ErrFileNotFound},
		{name: "unreadable book", fs: unreadable("smoke"), paths: []string{"smoke"}, wantErr: errFs},
		{name: "unreadable subdirectory of a book", fs: unreadable("smoke/ch1"), paths: []string{"smoke"}, wantErr: errFs},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fs := newFs(t, files)
			if tt.fs != nil {
				fs = tt.fs(t)
			}

			// Act
			got, err := NewDiscovery(fs).Discover(tt.paths)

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

func TestUnitIsBook(t *testing.T) {
	tests := []struct {
		name string
		unit Unit
		want bool
	}{
		{name: "book", unit: Unit{Book: "smoke", Path: "books/smoke"}, want: true},
		{name: "feature file", unit: Unit{Path: "single.feature"}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.unit.IsBook()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
