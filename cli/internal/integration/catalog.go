package integration

import (
	"slices"
	"strings"

	"github.com/delfimarime/hecate/cli/internal/integration/service"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

// Sentence is a sentence of Hecate's vocabulary as its reader sees it.
type Sentence struct {
	Keyword     string
	Text        string
	Description string
	Example     string
	Expression  expression.Expression
	// Columns are those of the sentence's {table}; nil without one.
	Columns []Column
}

// Column is a column of a sentence's table, with the placeholder type its cells take.
type Column struct {
	Name     string
	Required bool
	Type     string
}

// coreSentences are the sentences bindToRepository and bindToEngine bind, the Git-only
// ones (gitBindings) aside.
var coreSentences = []sentence{
	sentenceProject,
	sentenceMergeRequestIsOpen,
	sentenceBranch,
	sentenceNewBranch,
	sentenceNewBranchMatching,
	sentenceFileIsStagedWith,
	sentenceNpmPackageVersionIsStagedAs,
	sentenceNpmPackageVersionInIsStagedAs,
	sentenceMavenProjectVersionIsStagedAs,
	sentenceMavenProjectVersionInIsStagedAs,
	sentenceGoVersionIsStagedAs,
	sentenceGoVersionInIsStagedAs,
	sentenceGoToolchainIsStagedAs,
	sentenceGoToolchainInIsStagedAs,
	sentenceCommitIsPushed,
	sentenceMergeRequestIsOpenedInto,
	sentenceUsingWorkflow,
	sentenceWorkflowIsStartedOnBranch,
	sentenceWorkflowIsStartedOnBranchWithVariables,
	sentenceWorkflowIsStartedOnCommit,
	sentenceWorkflowIsStartedOnCommitWithVariables,
	sentenceUserTriggersJob,
	sentenceUserTriggersJobWithVariables,
	sentenceWorkflowStatusShouldBe,
	sentenceWorkflowShouldTakeAtMost,
	sentenceWorkflowShouldTakeAtLeast,
	sentenceWorkflowShouldHaveAnArtifact,
	sentenceWorkflowShouldHaveTheArtifacts,
	sentenceJobsShouldBe,
	sentenceJobsShouldBeExactly,
	sentenceJobShouldExist,
	sentenceNoJobShouldExist,
	sentenceJobStatusShouldBe,
	sentenceJobShouldTakeAtMost,
	sentenceJobShouldTakeAtLeast,
	sentenceJobLogShouldContain,
	sentenceJobLogShouldNotContain,
	sentenceJobLogShouldMatch,
	sentenceJobLogShouldNotMatch,
	sentenceJobShouldHaveAnArtifact,
	sentenceJobShouldHaveTheArtifacts,
}

// columnTypes are the placeholder types of the table columns whose cells the decoders
// check; every other column is text.
func columnTypes() map[string]string {
	modes := make([]string, len(service.StartModes))
	for i, m := range service.StartModes {
		modes[i] = string(m)
	}
	return map[string]string{"start": "enum:" + strings.Join(modes, ","), "status": "status"}
}

// Sentences are the sentences usable on an engine, in declaration order: the Git-only
// ones only when gitEngine, the engine being the repository's own CI.
func Sentences(gitEngine bool) []Sentence {
	all := slices.Clone(coreSentences)
	if gitEngine {
		for _, gb := range gitBindings {
			all = append(all, gb.sentence)
		}
	}
	types := columnTypes()
	out := make([]Sentence, 0, len(all))
	for _, s := range all {
		d := Sentence{
			Keyword: string(s.keyword), Text: s.text, Description: s.description, Example: s.example,
			Expression: expression.MustParse(s.text),
		}
		for _, c := range s.table {
			t, ok := types[c.Name]
			if !ok {
				t = "string"
			}
			d.Columns = append(d.Columns, Column{Name: c.Name, Required: c.Required, Type: t})
		}
		out = append(out, d)
	}
	return out
}
