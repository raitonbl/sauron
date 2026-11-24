package service

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	gherkin "github.com/cucumber/gherkin/go/v42"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// describe prints each pickle as "<line> <name>: <step>, <step>".
func describe(pickles []*messages.Pickle) []string {
	out := make([]string, 0, len(pickles))
	for _, p := range pickles {
		steps := make([]string, 0, len(p.Steps))
		for _, st := range p.Steps {
			steps = append(steps, st.Text)
		}
		out = append(out, fmt.Sprintf("%d %s: %s", p.Location.Line, p.Name, strings.Join(steps, ", ")))
	}
	return out
}

// pickles parses content as godog does.
func pickles(t *testing.T, content []byte) []*messages.Pickle {
	t.Helper()
	newID := (&messages.Incrementing{}).NewId
	doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(content), newID)
	require.NoError(t, err)
	return gherkin.Pickles(*doc, "a.feature", newID)
}

func TestSplitScenarios(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    [][]string
	}{
		{
			name: "each scenario alone, after the background, on the lines it was written on",
			content: "Feature: a\n" +
				"  Background:\n    Given bg\n" +
				"  Scenario: one\n    Given a\n" +
				"  # a comment\n  @slow\n  Scenario: two\n    Given b\n      \"\"\"\n      Scenario: not one\n      \"\"\"\n    Then c\n",
			want: [][]string{
				{"4 one: bg, a"},
				{"8 two: bg, b, c"},
			},
		},
		{
			name: "each row of an outline alone",
			content: "Feature: a\n" +
				"  Scenario Outline: deploy <env>\n    Given <env>\n" +
				"    Examples: first\n      | env |\n      | dev |\n\n      | qa  |\n" +
				"    @prod\n    Examples: second\n      | env  |\n      | prod |\n" +
				"  Scenario: after\n    Given z\n",
			want: [][]string{
				{"6 deploy dev: dev"},
				{"8 deploy qa: qa"},
				{"12 deploy prod: prod"},
				{"13 after: z"},
			},
		},
		{
			name: "a rule's scenario keeps both backgrounds",
			content: "Feature: a\n" +
				"  Background:\n    Given bg\n" +
				"  Scenario: before\n    Given a\n" +
				"  @tagged\n  Rule: first\n    Background:\n      Given rule bg\n    Scenario: in rule\n      Given b\n" +
				"  Rule: second\n    Scenario: last\n      Given c\n",
			want: [][]string{
				{"4 before: bg, a"},
				{"10 in rule: bg, rule bg, b"},
				{"13 last: bg, c"},
			},
		},
		{
			name:    "a feature tagged @serial is one batch of every scenario, as written",
			content: "@serial\nFeature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n",
			want:    [][]string{{"3 one: a", "5 two: b"}},
		},
		{
			name:    "a scenario tagged @serial does not make its feature serial",
			content: "Feature: a\n  @serial\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n",
			want:    [][]string{{"3 one: a"}, {"5 two: b"}},
		},
		{
			name:    "a scenario without steps is a batch of its own",
			content: "Feature: a\n  Scenario: one\n    Given a\n  Scenario: empty\n",
			want:    [][]string{{"2 one: a"}, {"4 empty: "}},
		},
		{
			name:    "a feature without scenarios has no batch",
			content: "Feature: a\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			feature := newFeature(t, "a.feature", tt.content)

			// Act
			got, err := splitScenarios(feature)

			// Assert
			require.NoError(t, err)
			require.Len(t, got, len(tt.want))
			for i, part := range got {
				assert.Equal(t, feature.Source, part.Source)
				assert.Equal(t, tt.want[i], describe(part.Pickles))
				assert.Equal(t, tt.want[i], describe(pickles(t, part.Contents)), "what godog parses of %q", part.Contents)
				assert.Equal(t, strings.Count(tt.content, "\n"), bytes.Count(part.Contents, []byte("\n")))
			}
		})
	}
}

func TestSplitScenariosRefusesAFileItCannotParse(t *testing.T) {
	// Arrange
	feature := Feature{Source: Source{Path: "a.feature"}, Contents: []byte(broken)}

	// Act
	_, err := splitScenarios(feature)

	// Assert
	require.ErrorContains(t, err, "execution: a.feature")
}

func TestSplitScenariosKeepsTheLineEnding(t *testing.T) {
	// Arrange
	feature := Feature{Contents: []byte("Feature: a\r\n  Scenario: one\r\n    Given a\r\n  Scenario: two\r\n    Given b")}

	// Act
	got, err := splitScenarios(feature)

	// Assert
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "Feature: a\r\n  Scenario: one\r\n    Given a\r\n\r\n", string(got[0].Contents))
	assert.Equal(t, "Feature: a\r\n\r\n\r\n  Scenario: two\r\n    Given b", string(got[1].Contents))
}
