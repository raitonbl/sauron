package discovery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/oklog/ulid/v2"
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

func TestFeatureParserParse(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"deploy.feature": "Feature: Deploy\n  Scenario Outline: Deploy on <service>\n    Given service \"<service>\"\n\n    Examples:\n      | service         |\n      | internal-gitlab |\n      | github-org      |\n",
		"preset.feature": "@sauron_preset_prod\nFeature: Deploy\n  @sauron_preset_dev\n  Scenario: y\n    Given a\n",
		"empty.feature":  "",
		"broken.feature": "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n",
	})
	require.NoError(t, os.Mkdir(filepath.Join(dir, "folder.feature"), 0o750))
	tests := []struct {
		name       string
		path       string
		wantNames  []string
		wantPreset string
		wantMsg    string
	}{
		{name: "the feature's own preset tag, not its scenario's", path: "preset.feature", wantNames: []string{"y"}, wantPreset: "prod"},
		{name: "an outline compiles one scenario per row", path: "deploy.feature", wantNames: []string{"Deploy on internal-gitlab", "Deploy on github-org"}},
		{name: "an empty file has no scenario", path: "empty.feature"},
		{name: "a syntax error names the file", path: "broken.feature", wantMsg: "parser: " + filepath.Join(dir, "broken.feature")},
		{name: "a missing file", path: "absent.feature", wantMsg: "parser: open " + filepath.Join(dir, "absent.feature")},
		{name: "a folder", path: "folder.feature", wantMsg: "parser: " + filepath.Join(dir, "folder.feature") + ": not a regular file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			src := model.FeatureSource{Path: filepath.Join(dir, tt.path)}

			// Act
			got, err := newFeatureParser(noop.NewTracerProvider().Tracer("")).Parse(t.Context(), src)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, src, got.Source)
			var names []string
			for _, p := range got.Pickles {
				names = append(names, p.Name)
			}
			assert.Equal(t, tt.wantNames, names)
			assert.Equal(t, tt.wantPreset, got.Preset)
		})
	}
}

func TestFeatureParserParseReadsAFolderFileThroughTheRoot(t *testing.T) {
	// Arrange
	dir := writeFiles(t, map[string]string{"sub/a.feature": minimal})
	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	src := model.FeatureSource{Path: filepath.Join("elsewhere", "sub", "a.feature"), Project: "p", Dir: "sub", Root: root}

	// Act
	got, err := newFeatureParser(noop.NewTracerProvider().Tracer("")).Parse(t.Context(), src)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "x", got.Name)
	assert.Equal(t, []byte(minimal), got.Contents)
}

func TestFeatureParserParseSpan(t *testing.T) {
	tests := []struct {
		name       string
		content    string
		wantStatus codes.Code
	}{
		{name: "a parsed file", content: "Feature: f\n  Scenario: s\n    Given a step\n", wantStatus: codes.Unset},
		{name: "a file that does not parse", content: "not gherkin at all\n", wantStatus: codes.Error},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			recorder := tracetest.NewSpanRecorder()
			tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
			path := filepath.Join(writeFiles(t, map[string]string{"a.feature": tt.content}), "a.feature")

			// Act
			_, _ = newFeatureParser(tp.Tracer("")).Parse(t.Context(), model.FeatureSource{Path: path})

			// Assert
			spans := recorder.Ended()
			require.Len(t, spans, 1)
			assert.Equal(t, "parse", spans[0].Name())
			assert.Equal(t, tt.wantStatus, spans[0].Status().Code)
			assert.Contains(t, spans[0].Attributes(), attribute.String("sauron.feature.path", path))
		})
	}
}

func TestFeatureParserRecordsGroups(t *testing.T) {
	tests := []struct {
		name       string
		content    string
		wantGroups map[string]string
		wantErr    error
		wantMsg    string
	}{
		{
			name:       "no group tag",
			content:    "@smoke\nFeature: x\n  Scenario: a\n    Given a\n",
			wantGroups: map[string]string{"a": ""},
		},
		{
			name:       "a tag on the feature",
			content:    "@sauron_group_f\nFeature: x\n  Scenario: a\n    Given a\n  Scenario: b\n    Given a\n",
			wantGroups: map[string]string{"a": "f", "b": "f"},
		},
		{
			name:       "a tag on the rule",
			content:    "Feature: x\n  @sauron_group_r\n  Rule: r\n    Scenario: a\n      Given a\n  Rule: s\n    Scenario: b\n      Given a\n",
			wantGroups: map[string]string{"a": "r", "b": ""},
		},
		{
			name:       "a tag on the scenario",
			content:    "Feature: x\n  @sauron_group_s\n  Scenario: a\n    Given a\n  Scenario: b\n    Given a\n",
			wantGroups: map[string]string{"a": "s", "b": ""},
		},
		{
			name: "a tag on the examples",
			content: "Feature: x\n  Scenario Outline: <v>\n    Given <v>\n" +
				"    @sauron_group_e\n    Examples:\n      | v |\n      | 1 |\n" +
				"    Examples:\n      | v |\n      | 2 |\n",
			wantGroups: map[string]string{"1": "e", "2": ""},
		},
		{
			name:       "the same group at two levels",
			content:    "@sauron_group_g\nFeature: x\n  @sauron_group_g\n  Scenario: a\n    Given a\n",
			wantGroups: map[string]string{"a": "g"},
		},
		{
			name:       "two groups on one scenario come back with the feature",
			content:    "@sauron_group_a\nFeature: x\n  @sauron_group_b\n  Scenario: a\n    Given a\n",
			wantGroups: map[string]string{"a": ""},
			wantErr:    errGroupConflict,
			wantMsg:    "group: scenario is in two groups: a.feature:4: @sauron_group_a and @sauron_group_b",
		},
		{
			name:       "a name godog would read as a filter comes back with the feature",
			content:    "Feature: x\n  @sauron_group_deploy,prod\n  Scenario: a\n    Given a\n",
			wantGroups: map[string]string{"a": ""},
			wantErr:    errInvalidGroupName,
			wantMsg:    "group: invalid name: a.feature:3: @sauron_group_deploy,prod: no ',', '~' or '&&'",
		},
		{
			name:       "an and in the name",
			content:    "Feature: x\n  @sauron_group_deploy&&prod\n  Scenario: a\n    Given a\n",
			wantGroups: map[string]string{"a": ""},
			wantErr:    errInvalidGroupName,
			wantMsg:    "group: invalid name: a.feature:3: @sauron_group_deploy&&prod: no ',', '~' or '&&'",
		},
		{
			name:       "a tilde in the name",
			content:    "@sauron_group_~deploy\nFeature: x\n  Scenario: a\n    Given a\n",
			wantGroups: map[string]string{"a": ""},
			wantErr:    errInvalidGroupName,
			wantMsg:    "group: invalid name: a.feature:3: @sauron_group_~deploy: no ',', '~' or '&&'",
		},
		{
			name:       "a single ampersand in the name",
			content:    "Feature: x\n  @sauron_group_a&b\n  Scenario: a\n    Given a\n",
			wantGroups: map[string]string{"a": "a&b"},
		},
		{
			name: "every scenario in error, joined in the order written",
			content: "@sauron_group_a\nFeature: x\n  @sauron_group_b\n  Scenario: a\n    Given a\n" +
				"  @sauron_group_c,d\n  Scenario: b\n    Given a\n  Scenario: c\n    Given a\n",
			wantGroups: map[string]string{"a": "", "b": "", "c": "a"},
			wantErr:    errGroupConflict,
			wantMsg: "group: scenario is in two groups: a.feature:4: @sauron_group_a and @sauron_group_b\n" +
				"group: invalid name: a.feature:7: @sauron_group_c,d: no ',', '~' or '&&'",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, map[string]string{"a.feature": tt.content})
			src := model.FeatureSource{Path: filepath.Join(dir, "a.feature")}

			// Act
			got, err := newFeatureParser(noop.NewTracerProvider().Tracer("")).Parse(t.Context(), src)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, tt.wantMsg, strings.ReplaceAll(err.Error(), dir+string(filepath.Separator), ""))
			} else {
				require.NoError(t, err)
			}
			groups := map[string]string{}
			for _, p := range got.Pickles {
				groups[p.Name] = got.GroupOf(p)
			}
			assert.Equal(t, tt.wantGroups, groups)
		})
	}
}

func TestFeatureParserKeepsStepKeywords(t *testing.T) {
	tests := []struct {
		name         string
		content      string
		wantKeywords map[string][]string
		wantErr      error
		wantMsg      string
	}{
		{
			name: "each step's keyword as written, And, But and * included",
			content: "Feature: x\n  Scenario: a\n    Given a tag\n    And a branch\n    When it runs\n" +
				"    Then it passes\n    But nothing is retried\n    * a job is kept\n",
			wantKeywords: map[string][]string{"a": {"Given", "And", "When", "Then", "But", "*"}},
		},
		{
			name: "the background's steps in every scenario, a rule's background in its own",
			content: "Feature: x\n  Background:\n    Given a project\n    And a branch\n  Scenario: a\n    When it runs\n" +
				"  Rule: r\n    Background:\n      But no cache\n    Scenario: b\n      Then it passes\n",
			wantKeywords: map[string][]string{"a": {"Given", "And", "When"}, "b": {"Given", "And", "But", "Then"}},
		},
		{
			name: "every row of an outline",
			content: "Feature: x\n  Scenario Outline: <v>\n    Given <v>\n    And then <v>\n" +
				"    Examples:\n      | v |\n      | 1 |\n      | 2 |\n",
			wantKeywords: map[string][]string{"1": {"Given", "And"}, "2": {"Given", "And"}},
		},
		{
			name:         "another language's keywords",
			content:      "# language: fr\nFonctionnalité: x\n  Scénario: a\n    Soit un projet\n    Et une branche\n    Mais aucun cache\n",
			wantKeywords: map[string][]string{"a": {"Soit", "Et", "Mais"}},
		},
		{
			name:         "the keywords come back with a group error",
			content:      "@sauron_group_a\nFeature: x\n  @sauron_group_b\n  Scenario: a\n    Given a\n    And b\n",
			wantKeywords: map[string][]string{"a": {"Given", "And"}},
			wantErr:      errGroupConflict,
			wantMsg:      "group: scenario is in two groups",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, map[string]string{"a.feature": tt.content})
			src := model.FeatureSource{Path: filepath.Join(dir, "a.feature")}

			// Act
			got, err := newFeatureParser(noop.NewTracerProvider().Tracer("")).Parse(t.Context(), src)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
			} else {
				require.NoError(t, err)
			}
			keywords := map[string][]string{}
			for _, p := range got.Pickles {
				for _, s := range p.Steps {
					keywords[p.Name] = append(keywords[p.Name], got.KeywordOf(s))
				}
			}
			assert.Equal(t, tt.wantKeywords, keywords)
		})
	}
}

func TestFeatureParserKeepsScenariosAsWritten(t *testing.T) {
	// Arrange
	content := `@release
Feature: x

  @smoke @release
  @slow
  Scenario: tagged
    Given a table:
      | a |
      | b |

  Scenario: a doc string
    Given a text:
      """
      one
      two
      """

  Rule: r

    @rule
    Scenario Outline: <v>
      Given <v>

      @examples
      Examples:
        | v |
        | 1 |
        | 2 |
`
	dir := writeFiles(t, map[string]string{"a.feature": content})

	// Act
	got, err := newFeatureParser(noop.NewTracerProvider().Tracer("")).Parse(t.Context(), model.FeatureSource{Path: filepath.Join(dir, "a.feature")})

	// Assert
	require.NoError(t, err)
	written := map[string]model.WrittenScenario{}
	for _, p := range got.Pickles {
		written[p.Name] = got.ScenarioByPickleID[p.Id]
	}
	outline := model.WrittenScenario{FirstLine: 20, LastLine: 28, Tags: []string{"@release", "@rule"}}
	assert.Equal(t, map[string]model.WrittenScenario{
		"tagged":       {FirstLine: 4, LastLine: 9, Tags: []string{"@release", "@smoke", "@slow"}},
		"a doc string": {FirstLine: 11, LastLine: 16, Tags: []string{"@release"}},
		"1":            outline,
		"2":            outline,
	}, written)
}

func TestFeatureParser(t *testing.T) {
	writeFeature := func(t *testing.T, content string) string {
		t.Helper()
		return filepath.Join(writeFiles(t, map[string]string{"a.feature": content}), "a.feature")
	}
	parse := func(t *testing.T, path string) (model.FeatureFile, error) {
		t.Helper()
		return newFeatureParser(noop.NewTracerProvider().Tracer("")).Parse(t.Context(), model.FeatureSource{Path: path})
	}
	stepLines := func(f model.FeatureFile, p *messages.Pickle) []int64 {
		var lines []int64
		for _, s := range p.Steps {
			lines = append(lines, f.LineOf(s))
		}
		return lines
	}
	ids := func(f model.FeatureFile) []string {
		got := []string{f.ID}
		for _, p := range f.Pickles {
			got = append(got, p.Id)
		}
		return got
	}

	t.Run("feature data", func(t *testing.T) {
		// Arrange
		content := "Feature: Deploy\n  Rolls out\n  on tag\n\n  Background:\n    Given a\n\n  Scenario: S\n    When b\n    And c\n"
		path := writeFeature(t, content)

		// Act
		got, err := parse(t, path)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "Deploy", got.Name)
		assert.Equal(t, "Rolls out\non tag", got.Description)
		require.Len(t, got.Pickles, 1)
		for _, id := range ids(got) {
			_, err := ulid.ParseStrict(id)
			assert.NoError(t, err, id)
		}
		assert.Equal(t, []int64{6, 9, 10}, stepLines(got, got.Pickles[0]))
		var keywords []string
		for _, s := range got.Pickles[0].Steps {
			keywords = append(keywords, got.KeywordOf(s))
		}
		assert.Equal(t, []string{"Given", "When", "And"}, keywords)
	})

	t.Run("an outline's rows share their step lines and have ids of their own", func(t *testing.T) {
		// Arrange
		content := "Feature: x\n  Scenario Outline: <v>\n    Given <v>\n    And then <v>\n" +
			"    Examples:\n      | v |\n      | 1 |\n      | 2 |\n"
		path := writeFeature(t, content)

		// Act
		got, err := parse(t, path)

		// Assert
		require.NoError(t, err)
		require.Len(t, got.Pickles, 2)
		assert.NotEqual(t, got.Pickles[0].Id, got.Pickles[1].Id)
		assert.Equal(t, []int64{3, 4}, stepLines(got, got.Pickles[0]))
		assert.Equal(t, []int64{3, 4}, stepLines(got, got.Pickles[1]))
	})

	t.Run("ids differ across parses and across files", func(t *testing.T) {
		// Arrange
		dir := writeFiles(t, map[string]string{"a.feature": minimal, "b.feature": minimal})
		parser := newFeatureParser(noop.NewTracerProvider().Tracer(""))
		seen := map[string]bool{}

		for _, name := range []string{"a.feature", "a.feature", "b.feature"} {
			// Act
			got, err := parser.Parse(t.Context(), model.FeatureSource{Path: filepath.Join(dir, name)})

			// Assert
			require.NoError(t, err)
			for _, id := range ids(got) {
				assert.False(t, seen[id], id)
				seen[id] = true
			}
		}
	})

	t.Run("a syntax error names each line", func(t *testing.T) {
		// Arrange
		content := "Feature: x\n  Scenario: y\n    Given a\n    bad one\n    Given b\n    bad two\n"
		path := writeFeature(t, content)

		// Act
		_, err := parse(t, path)

		// Assert
		require.Error(t, err)
		assert.True(t, strings.HasPrefix(err.Error(), "parser: "+path+": "), err.Error())
		joined, ok := err.(interface{ Unwrap() []error })
		require.True(t, ok)
		var lines []int64
		for _, e := range joined.Unwrap() {
			var lineErr *model.LineError
			require.ErrorAs(t, e, &lineErr)
			lines = append(lines, lineErr.Line)
		}
		assert.Equal(t, []int64{4, 6}, lines)
	})

	t.Run("a group error wraps ErrGroupTag and names the scenario's line", func(t *testing.T) {
		// Arrange
		content := "Feature: x\n  Scenario: a\n    Given a\n  @sauron_group_a @sauron_group_b\n  Scenario: b\n    Given a\n"
		path := writeFeature(t, content)

		// Act
		got, err := parse(t, path)

		// Assert
		require.ErrorIs(t, err, service.ErrGroupTag)
		var lineErr *model.LineError
		require.ErrorAs(t, err, &lineErr)
		assert.Equal(t, int64(5), lineErr.Line)
		assert.NotEmpty(t, got.ID)
		assert.Len(t, got.Pickles, 2)
	})
}
