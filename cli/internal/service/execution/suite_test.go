package execution

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/service"
)

func baseNames(s suiteSpec) []string {
	return fileNames(s.Features)
}

func fileNames(features []service.Feature) []string {
	var out []string
	for _, f := range features {
		out = append(out, filepath.Base(f.Source.Path))
	}
	return out
}

// scenariosBySuite is, by suite ("" for the ungrouped) and by file, the names of the
// scenarios the suite holds.
func scenariosBySuite(plan suitePlan) map[string]map[string][]string {
	suites := plan.Groups
	if plan.Ungrouped != nil {
		suites = append(slices.Clone(suites), *plan.Ungrouped)
	}
	out := map[string]map[string][]string{}
	for _, s := range suites {
		out[s.Group] = map[string][]string{}
		for _, f := range s.Features {
			for _, p := range f.Pickles {
				name := filepath.Base(f.Source.Path)
				out[s.Group][name] = append(out[s.Group][name], p.Name)
			}
		}
	}
	return out
}

// assertPlanHolds checks only the expectations a row sets.
func assertPlanHolds(t *testing.T, got suitePlan, wantScenarios map[string]map[string][]string, wantFeatures []string) {
	t.Helper()
	if wantScenarios != nil {
		assert.Equal(t, wantScenarios, scenariosBySuite(got))
	}
	if wantFeatures != nil {
		assert.ElementsMatch(t, wantFeatures, fileNames(got.Features))
	}
}

// parseAll writes the [name, content] files under one folder and parses them in order.
func parseAll(t *testing.T, files [][2]string) []service.Feature {
	t.Helper()
	contents := map[string]string{}
	for _, f := range files {
		contents[f[0]] = f[1]
	}
	dir := writeFiles(t, contents)
	var features []service.Feature
	for _, f := range files {
		feature, err := localFiles{}.Parse(t.Context(), service.Source{Path: filepath.Join(dir, f[0])})
		require.NoError(t, err)
		features = append(features, feature)
	}
	return features
}

func TestPlanSuites(t *testing.T) {
	grouped := func(g string) string {
		return "@sauron_group_" + g + "\nFeature: x\n  Scenario: a\n    Given a\n"
	}
	const plain = "Feature: x\n  Scenario: a\n    Given a\n"
	const mixed = "Feature: x\n  @sauron_group_b\n  Scenario: a\n    Given a\n  Scenario: b\n    Given a\n"
	tests := []struct {
		name          string
		files         [][2]string
		wantTags      string
		wantUngrouped []string
		wantGroups    map[string][]string
		// wantScenarios is, by suite ("" for the ungrouped) and by file, the scenarios it holds.
		wantScenarios map[string]map[string][]string
		wantFeatures  []string
	}{
		{name: "no group has no filter", files: [][2]string{{"a.feature", plain}}, wantUngrouped: []string{"a.feature"}, wantGroups: map[string][]string{}},
		{
			name:          "filter lists every group sorted",
			files:         [][2]string{{"a.feature", mixed}, {"b.feature", grouped("a")}, {"c.feature", grouped("b")}},
			wantTags:      "~@sauron_group_a&&~@sauron_group_b",
			wantUngrouped: []string{"a.feature"},
			wantGroups:    map[string][]string{"a": {"b.feature"}, "b": {"a.feature", "c.feature"}},
		},
		{
			name:          "group files in path order whatever the input order",
			files:         [][2]string{{"z.feature", grouped("g")}, {"a.feature", grouped("g")}, {"m.feature", plain}},
			wantTags:      "~@sauron_group_g",
			wantUngrouped: []string{"m.feature"},
			wantGroups:    map[string][]string{"g": {"a.feature", "z.feature"}},
		},
		{
			name:       "only grouped scenarios leave no ungrouped suite",
			files:      [][2]string{{"a.feature", grouped("g")}},
			wantGroups: map[string][]string{"g": {"a.feature"}},
			wantTags:   "~@sauron_group_g",
		},
		{
			name:          "each suite holds only its own scenarios of a mixed file",
			files:         [][2]string{{"a.feature", mixed}, {"b.feature", grouped("b")}},
			wantTags:      "~@sauron_group_b",
			wantUngrouped: []string{"a.feature"},
			wantGroups:    map[string][]string{"b": {"a.feature", "b.feature"}},
			wantScenarios: map[string]map[string][]string{
				"":  {"a.feature": {"b"}},
				"b": {"a.feature": {"a"}, "b.feature": {"a"}},
			},
		},
		{
			name: "each suite holds only its own rows of an outline",
			files: [][2]string{{"a.feature", "Feature: x\n  Scenario Outline: <v>\n    Given <v>\n" +
				"    @sauron_group_e\n    Examples:\n      | v |\n      | 1 |\n" +
				"    Examples:\n      | v |\n      | 2 |\n"}},
			wantTags:      "~@sauron_group_e",
			wantUngrouped: []string{"a.feature"},
			wantGroups:    map[string][]string{"e": {"a.feature"}},
			wantScenarios: map[string]map[string][]string{"": {"a.feature": {"2"}}, "e": {"a.feature": {"1"}}},
		},
		{
			name:          "the plan holds every feature file",
			files:         [][2]string{{"z.feature", grouped("g")}, {"a.feature", plain}, {"m.feature", mixed}},
			wantTags:      "~@sauron_group_b&&~@sauron_group_g",
			wantUngrouped: []string{"a.feature", "m.feature"},
			wantGroups:    map[string][]string{"b": {"m.feature"}, "g": {"z.feature"}},
			wantFeatures:  []string{"a.feature", "m.feature", "z.feature"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			features := parseAll(t, tt.files)

			// Act
			got := planSuites(features)

			// Assert
			if tt.wantUngrouped == nil {
				assert.Nil(t, got.Ungrouped)
			} else {
				require.NotNil(t, got.Ungrouped)
				assert.Equal(t, tt.wantTags, got.Ungrouped.Tags)
				assert.Equal(t, tt.wantUngrouped, baseNames(*got.Ungrouped))
			}
			assert.Len(t, got.Groups, len(tt.wantGroups))
			for _, g := range got.Groups {
				assert.Equal(t, "@sauron_group_"+g.Group, g.Tags)
				assert.Equal(t, tt.wantGroups[g.Group], baseNames(g))
			}
			assertPlanHolds(t, got, tt.wantScenarios, tt.wantFeatures)
		})
	}
}
