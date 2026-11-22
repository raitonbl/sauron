package integration

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

func TestCoreSentencesAreTheBoundOnes(t *testing.T) {
	// Arrange
	repository, engine, _ := contracts(true)
	steps := recorder{}
	b := binder{runtime.NewBinder(nil, decoders()...)}
	bindToRepository(steps, b, repository)
	bindToEngine(steps, b, engine)

	// Act
	var got []string
	for _, s := range Sentences(true) {
		got = append(got, runtime.MustParse(s.Text).Regexp)
	}

	// Assert
	var want []string
	for re := range steps {
		want = append(want, re)
	}
	assert.ElementsMatch(t, want, got)
}

func TestSentences(t *testing.T) {
	tests := []struct {
		name      string
		gitEngine bool
		wantGit   bool
	}{
		{name: "the repository's own CI has the Git-only sentences", gitEngine: true, wantGit: true},
		{name: "another engine has none", gitEngine: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := Sentences(tt.gitEngine)

			// Assert
			for _, gb := range gitBindings {
				contains := slices.ContainsFunc(got, func(s Sentence) bool { return s.Text == gb.sentence.text })
				assert.Equal(t, tt.wantGit, contains, gb.sentence.text)
			}
			assert.Len(t, got, len(coreSentences)+map[bool]int{true: len(gitBindings)}[tt.wantGit])
		})
	}
}

func TestSentencesDescribeEachSentence(t *testing.T) {
	tests := []struct {
		name string
		text string
		want Sentence
	}{
		{
			name: "a sentence without a block",
			text: sentenceJobStatusShouldBe.text,
			want: Sentence{
				Keyword: "Then", Text: sentenceJobStatusShouldBe.text,
				Description: sentenceJobStatusShouldBe.description, Example: sentenceJobStatusShouldBe.example,
				Expression: expression.MustParse(sentenceJobStatusShouldBe.text),
			},
		},
		{
			name: "a table's columns, each with its type",
			text: sentenceJobsShouldBe.text,
			want: Sentence{
				Keyword: "Then", Text: sentenceJobsShouldBe.text,
				Description: sentenceJobsShouldBe.description, Example: sentenceJobsShouldBe.example,
				Expression: expression.MustParse(sentenceJobsShouldBe.text),
				Columns: []Column{
					{Name: "name", Required: true, Type: "string"},
					{Name: "runs after", Type: "string"},
					{Name: "stage", Type: "string"},
					{Name: "start", Type: "enum:AUTO,MANUAL"},
					{Name: "status", Type: "status"},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := Sentences(true)

			// Assert
			i := slices.IndexFunc(got, func(s Sentence) bool { return s.Text == tt.text })
			require.GreaterOrEqual(t, i, 0)
			assert.Equal(t, tt.want, got[i])
		})
	}
}

// TestSentenceTablesAreTheDecoders checks a sentence declares columns exactly when it
// takes a table, and that its test table's header has only those columns.
func TestSentenceTablesAreTheDecoders(t *testing.T) {
	for _, tc := range sentenceCases {
		t.Run(tc.sentence.text, func(t *testing.T) {
			// Arrange
			block := expression.MustParse(tc.sentence.text).Block

			// Act
			var names []string
			for _, c := range tc.sentence.table {
				names = append(names, c.Name)
			}

			// Assert
			assert.Equal(t, block == expression.TableBlock, len(names) > 0)
			if tc.table != nil {
				assert.Subset(t, names, tc.table[0])
			}
		})
	}
}
