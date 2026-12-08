package report

import (
	"strings"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

func TestAssignDirectories(t *testing.T) {
	feature := func(project, path string, names ...string) model.FeatureFile {
		f := model.FeatureFile{Source: model.FeatureSource{Path: path, Project: project}}
		for i, name := range names {
			f.Pickles = append(f.Pickles, &messages.Pickle{Id: path + name, Name: name, Location: &messages.Location{Line: int64(2 * (i + 1))}})
		}
		return f
	}
	inFolder := func(dir string, f model.FeatureFile) model.FeatureFile {
		f.Source.Dir = dir
		return f
	}
	long := strings.Repeat("a", 300)
	tests := []struct {
		name     string
		features []model.FeatureFile
		want     []string
	}{
		{
			name:     "a feature given directly",
			features: []model.FeatureFile{feature("", "deploy.feature", "Deploy waits")},
			want:     []string{"deploy/Deploy-waits"},
		},
		{
			name:     "a project's feature files",
			features: []model.FeatureFile{feature("smoke", "projects/smoke/a.feature", "Deploy"), feature("smoke", "projects/smoke/b.feature", "Deploy")},
			want:     []string{"smoke/a/Deploy", "smoke/b/Deploy"},
		},
		{
			name: "a folder's feature file keeps its extension, apart from the root's file of that name and from sub.feature",
			features: []model.FeatureFile{
				feature("smoke", "projects/smoke/a.feature", "a"),
				feature("smoke", "projects/smoke/sub.feature", "a"),
				inFolder("sub", feature("smoke", "projects/smoke/sub/a.feature", "a")),
			},
			want: []string{"smoke/a/a", "smoke/sub/a", "smoke/sub/a.feature/a"},
		},
		{
			name: "a root scenario named after a folder's feature file is numbered, so neither folder holds the other",
			features: []model.FeatureFile{
				feature("smoke", "projects/smoke/sub.feature", "a.feature", "A.Feature"),
				inFolder("sub", feature("smoke", "projects/smoke/sub/a.feature", "a")),
			},
			want: []string{"smoke/sub/a.feature[2]", "smoke/sub/A.Feature[3]", "smoke/sub/a.feature/a"},
		},
		{
			name:     "a second scenario of the same name is numbered in the order written",
			features: []model.FeatureFile{feature("", "deploy.feature", "Deploy waits", "Deploy waits", "Deploy waits")},
			want:     []string{"deploy/Deploy-waits", "deploy/Deploy-waits[2]", "deploy/Deploy-waits[3]"},
		},
		{
			name:     "names that differ only by case are numbered, each keeping its case",
			features: []model.FeatureFile{feature("", "deploy.feature", "Deploy", "deploy", "DEPLOY")},
			want:     []string{"deploy/Deploy", "deploy/deploy[2]", "deploy/DEPLOY[3]"},
		},
		{
			name:     "feature files that differ only by case are numbered by their scenarios",
			features: []model.FeatureFile{feature("smoke", "projects/smoke/A.feature", "Deploy"), feature("smoke", "projects/smoke/a.feature", "Deploy")},
			want:     []string{"smoke/A/Deploy", "smoke/a/Deploy[2]"},
		},
		{
			name:     "a long name is cut to 100 bytes",
			features: []model.FeatureFile{feature("", "deploy.feature", long)},
			want:     []string{"deploy/" + strings.Repeat("a", 100)},
		},
		{
			name:     "long names that are the same once cut are numbered",
			features: []model.FeatureFile{feature("", "deploy.feature", long+"x", long+"y")},
			want:     []string{"deploy/" + strings.Repeat("a", 100), "deploy/" + strings.Repeat("a", 100) + "[2]"},
		},
		{
			name:     "a long name is cut on a character",
			features: []model.FeatureFile{feature("", "deploy.feature", strings.Repeat("é", 300))},
			want:     []string{"deploy/" + strings.Repeat("é", 50)},
		},
		{
			name:     "path separators and punctuation",
			features: []model.FeatureFile{feature("", "deploy.feature", "a/b: c?", "///")},
			want:     []string{"deploy/a-b-c", "deploy/scenario"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			planned := plannedScenariosOf(tt.features)
			for i := range planned {
				planned[i].Directory = ""
			}

			// Act
			AssignDirectories(planned)

			// Assert
			got := make([]string, len(planned))
			for i, p := range planned {
				got[i] = p.Directory
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSlug(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "spaces", in: "Deploy waits for a manual trigger", want: "Deploy-waits-for-a-manual-trigger"},
		{name: "path separators and punctuation", in: "a/b: c?", want: "a-b-c"},
		{name: "keeps dots, dashes, underscores", in: "v1.2_rc-1", want: "v1.2_rc-1"},
		{name: "nothing usable", in: "///", want: "scenario"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := slug(tt.in)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
