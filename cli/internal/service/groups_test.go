package service

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

func groupsOf(t *testing.T, f Feature) []string {
	t.Helper()
	out := make([]string, 0, len(f.Pickles))
	for _, p := range f.Pickles {
		g, err := groupOf(p)
		require.NoError(t, err)
		out = append(out, g)
	}
	return out
}

func TestGroupOf(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []string
	}{
		{name: "no tag", content: "Feature: x\n  Scenario: a\n    Given a\n", want: []string{""}},
		{name: "ordinary tags are not groups", content: "@smoke @slow\nFeature: x\n  Scenario: a\n    Given a\n", want: []string{""}},
		{name: "feature tag cascades", content: "@sauron_group_f\nFeature: x\n  Scenario: a\n    Given a\n  Scenario: b\n    Given a\n", want: []string{"f", "f"}},
		{name: "rule tag cascades", content: "Feature: x\n  @sauron_group_r\n  Rule: r\n    Scenario: a\n      Given a\n  Rule: s\n    Scenario: b\n      Given a\n", want: []string{"r", ""}},
		{name: "scenario tag", content: "Feature: x\n  @sauron_group_s\n  Scenario: a\n    Given a\n  Scenario: b\n    Given a\n", want: []string{"s", ""}},
		{
			name: "examples tag groups one row and not its sibling",
			content: "Feature: x\n  Scenario Outline: a\n    Given <v>\n" +
				"    @sauron_group_e\n    Examples:\n      | v |\n      | 1 |\n" +
				"    Examples:\n      | v |\n      | 2 |\n",
			want: []string{"e", ""},
		},
		{name: "same group at two levels", content: "@sauron_group_g\nFeature: x\n  @sauron_group_g\n  Scenario: a\n    Given a\n", want: []string{"g"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			f := newFeature(t, "a.feature", tt.content)

			// Act
			got := groupsOf(t, f)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCheckGroups(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr error
		wantMsg []string
	}{
		{name: "no group", content: "Feature: x\n  Scenario: a\n    Given a\n"},
		{name: "same group at two levels", content: "@sauron_group_g\nFeature: x\n  @sauron_group_g\n  Scenario: a\n    Given a\n"},
		{
			name:    "two groups on one scenario",
			content: "@sauron_group_a\nFeature: x\n  @sauron_group_b\n  Scenario: s\n    Given a\n",
			wantErr: ErrGroupConflict,
			wantMsg: []string{"a.feature", ":4", "@sauron_group_a", "@sauron_group_b"},
		},
		{
			name:    "a comma in the name",
			content: "Feature: x\n  @sauron_group_deploy,prod\n  Scenario: s\n    Given a\n",
			wantErr: ErrGroupName,
			wantMsg: []string{"a.feature", ":3", "@sauron_group_deploy,prod"},
		},
		{
			name:    "an and in the name",
			content: "Feature: x\n  @sauron_group_deploy&&prod\n  Scenario: s\n    Given a\n",
			wantErr: ErrGroupName,
			wantMsg: []string{"a.feature", ":3", "@sauron_group_deploy&&prod"},
		},
		{
			name:    "a tilde in the name",
			content: "@sauron_group_~deploy\nFeature: x\n  Scenario: s\n    Given a\n",
			wantErr: ErrGroupName,
			wantMsg: []string{"a.feature", ":3", "@sauron_group_~deploy"},
		},
		{name: "a single ampersand in the name", content: "Feature: x\n  @sauron_group_a&b\n  Scenario: s\n    Given a\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			f := newFeature(t, "a.feature", tt.content)

			// Act
			err := CheckGroups(f)

			// Assert
			if tt.wantErr == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.wantErr)
			for _, m := range tt.wantMsg {
				assert.ErrorContains(t, err, m)
			}
		})
	}
}

func baseNames(s suiteSpec) []string {
	var out []string
	for _, f := range s.Features {
		out = append(out, filepath.Base(f.Source.Path))
	}
	return out
}

// parseAll writes the [name, content] files under one folder and parses them in order.
func parseAll(t *testing.T, files [][2]string) []Feature {
	t.Helper()
	contents := map[string]string{}
	for _, f := range files {
		contents[f[0]] = f[1]
	}
	dir := writeFiles(t, contents)
	var features []Feature
	for _, f := range files {
		feature, err := NewParser(noop.NewTracerProvider().Tracer("")).Parse(t.Context(), Source{Path: filepath.Join(dir, f[0])})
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
		wantErr       error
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
			name:    "conflict",
			files:   [][2]string{{"a.feature", "@sauron_group_a\nFeature: x\n  @sauron_group_b\n  Scenario: s\n    Given a\n"}},
			wantErr: ErrGroupConflict,
		},
		{
			name:    "a name godog would read as a filter",
			files:   [][2]string{{"a.feature", "Feature: x\n  @sauron_group_deploy,prod\n  Scenario: s\n    Given a\n  Scenario: t\n    Given a\n"}},
			wantErr: ErrGroupName,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			features := parseAll(t, tt.files)

			// Act
			got, err := planSuites(features)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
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
		})
	}
}
