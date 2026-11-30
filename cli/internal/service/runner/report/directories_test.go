package report

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// runnerScenarios is every scenario of features as the suite runner reports it: it parses the files
// again, so its pickle ids differ from the plan's.
func runnerScenarios(features []service.FeatureFile) []service.Pickle {
	var scenarios []service.Pickle
	for _, f := range features {
		for _, p := range f.Pickles {
			runners := *p
			runners.Id = "runner-" + p.Id
			scenarios = append(scenarios, service.Pickle{Source: f.Source, Pickle: &runners})
		}
	}
	return scenarios
}

func TestScenarioDirectories(t *testing.T) {
	feature := func(collection, path string, names ...string) service.FeatureFile {
		f := service.FeatureFile{Source: service.Source{Path: path, Collection: collection}}
		for i, name := range names {
			f.Pickles = append(f.Pickles, &messages.Pickle{Id: path + name, Name: name, Location: &messages.Location{Line: int64(2 * (i + 1))}})
		}
		return f
	}
	long := strings.Repeat("a", 300)
	tests := []struct {
		name     string
		features []service.FeatureFile
		want     []string
	}{
		{
			name:     "a feature given directly",
			features: []service.FeatureFile{feature("", "deploy.feature", "Deploy waits")},
			want:     []string{"deploy/Deploy-waits"},
		},
		{
			name:     "a collection's feature files",
			features: []service.FeatureFile{feature("smoke", "collections/smoke/a.feature", "Deploy"), feature("smoke", "collections/smoke/b.feature", "Deploy")},
			want:     []string{"smoke/a/Deploy", "smoke/b/Deploy"},
		},
		{
			name:     "a second scenario of the same name is numbered in the order written",
			features: []service.FeatureFile{feature("", "deploy.feature", "Deploy waits", "Deploy waits", "Deploy waits")},
			want:     []string{"deploy/Deploy-waits", "deploy/Deploy-waits[2]", "deploy/Deploy-waits[3]"},
		},
		{
			name:     "names that differ only by case are numbered, each keeping its case",
			features: []service.FeatureFile{feature("", "deploy.feature", "Deploy", "deploy", "DEPLOY")},
			want:     []string{"deploy/Deploy", "deploy/deploy[2]", "deploy/DEPLOY[3]"},
		},
		{
			name:     "feature files that differ only by case are numbered by their scenarios",
			features: []service.FeatureFile{feature("smoke", "collections/smoke/A.feature", "Deploy"), feature("smoke", "collections/smoke/a.feature", "Deploy")},
			want:     []string{"smoke/A/Deploy", "smoke/a/Deploy[2]"},
		},
		{
			name:     "a long name is cut to 100 bytes",
			features: []service.FeatureFile{feature("", "deploy.feature", long)},
			want:     []string{"deploy/" + strings.Repeat("a", 100)},
		},
		{
			name:     "long names that are the same once cut are numbered",
			features: []service.FeatureFile{feature("", "deploy.feature", long+"x", long+"y")},
			want:     []string{"deploy/" + strings.Repeat("a", 100), "deploy/" + strings.Repeat("a", 100) + "[2]"},
		},
		{
			name:     "a long name is cut on a character",
			features: []service.FeatureFile{feature("", "deploy.feature", strings.Repeat("é", 300))},
			want:     []string{"deploy/" + strings.Repeat("é", 50)},
		},
		{
			name:     "path separators and punctuation",
			features: []service.FeatureFile{feature("", "deploy.feature", "a/b: c?", "///")},
			want:     []string{"deploy/a-b-c", "deploy/scenario"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dirs := NewDirectories("out", plannedScenariosOf(tt.features))
			scenarios := runnerScenarios(tt.features)

			// Act
			got := make([]string, len(scenarios))
			for i, s := range slices.Backward(scenarios) {
				got[i] = dirs.Of(s)
			}

			// Assert
			want := make([]string, len(tt.want))
			for i, w := range tt.want {
				want[i] = filepath.Join("out", filepath.FromSlash(w))
			}
			assert.Equal(t, want, got)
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
