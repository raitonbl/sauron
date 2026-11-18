package orchestrator

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/engine/language"
)

const minimal = "Feature: x\n  Scenario: y\n    Given a\n"

func TestDiscover(t *testing.T) {
	fs := newFs(t, map[string]string{
		"smoke/a.feature":          minimal,
		"smoke/README.md":          "ignored",
		"smoke/ch1/b.gherkin":      minimal,
		"smoke/ch1/deep/c.feature": "ignored: two levels down",
		"smoke/ch2/d.feature":      minimal,
		"other/single.feature":     minimal,
		"other/notes.txt":          "not a feature",
		"empty/ch1/deep/x.feature": "ignored: two levels down",
	})
	smoke := Unit{Book: "smoke", Path: "smoke", Sources: []language.Source{
		{Path: "smoke/a.feature", Book: "smoke", Rel: "a.feature"},
		{Path: "smoke/ch1/b.gherkin", Book: "smoke", Rel: "ch1/b.gherkin"},
		{Path: "smoke/ch2/d.feature", Book: "smoke", Rel: "ch2/d.feature"},
	}}
	single := Unit{Path: "other/single.feature", Sources: []language.Source{{Path: "other/single.feature", Rel: "single.feature"}}}
	tests := []struct {
		name    string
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
		{name: "missing path", paths: []string{"absent"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewDiscovery(fs).Discover(tt.paths)
			if tt.want == nil {
				require.Error(t, err)
				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
