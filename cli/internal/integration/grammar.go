package integration

import (
	"regexp"
	"sync"

	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
	"github.com/delfimarime/hecate/cli/internal/integration/service"
)

// sentence declares one sentence of the language in the placeholder notation, and is
// bound to the workflow method that implements it, or to a closure that only maps its
// arguments to that method's. Only Hecate binds sentences; the
// providers implement the methods of integration/service and never see the grammar.
type sentence string

// regexp is the regular expression godog binds for s.
func (s sentence) regexp() string {
	return runtime.MustParse(string(s)).Regexp
}

// binder binds the grammar's sentences with the scenario's runtime.Binder.
type binder struct {
	*runtime.Binder
}

// decoders read the language's tables into the types the methods of
// integration/service take, so a table that is not valid fails the step before the
// method runs. A {status} needs none: service.Status unmarshals from text.
func decoders() []runtime.Option {
	return []runtime.Option{
		runtime.WithDecoder(service.ReadVariables),
		runtime.WithDecoder(service.ReadArtifacts),
		runtime.WithDecoder(service.ReadJobRows),
	}
}

// Bind returns the regular expression of s and a step function that fills and converts
// each value to fn's parameter and calls fn, for sc.Step. fn must match the sentence:
// the grammar's tests check every method.
func (b binder) Bind(s sentence, fn any) (string, any) {
	return b.MustBind(string(s), fn)
}

// The sentences of Repository.
const (
	// sentenceProject is implemented by Repository.Project.
	sentenceProject sentence = `the project {string}`
	// sentenceMergeRequestIsOpen is implemented by Repository.MergeRequestIsOpen.
	sentenceMergeRequestIsOpen sentence = `the merge request {int} is open`
	// sentenceBranch is implemented by Repository.Branch.
	sentenceBranch sentence = `the branch {string}`
	// sentenceNewBranch is implemented by Repository.NewBranch.
	sentenceNewBranch sentence = `a new branch {string} based on {string}`
	// sentenceNewBranchMatching is implemented by Repository.NewBranchMatching.
	sentenceNewBranchMatching sentence = `a new branch matching {glob} based on {string}`

	// sentenceFileIsStagedWith is implemented by Repository.FileIsStagedWith.
	sentenceFileIsStagedWith sentence = `the file {string} is staged with {docstring}`
	// sentenceNpmPackageVersionIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceNpmPackageVersionIsStagedAs sentence = `the npm package version is staged as {string}`
	// sentenceNpmPackageVersionInIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceNpmPackageVersionInIsStagedAs sentence = `the npm package version in {string} is staged as {string}`
	// sentenceMavenProjectVersionIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceMavenProjectVersionIsStagedAs sentence = `the maven project version is staged as {string}`
	// sentenceMavenProjectVersionInIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceMavenProjectVersionInIsStagedAs sentence = `the maven project version in {string} is staged as {string}`
	// sentenceGoVersionIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceGoVersionIsStagedAs sentence = `the go version is staged as {string}`
	// sentenceGoVersionInIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceGoVersionInIsStagedAs sentence = `the go version in {string} is staged as {string}`
	// sentenceGoToolchainIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceGoToolchainIsStagedAs sentence = `the go toolchain is staged as {string}`
	// sentenceGoToolchainInIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceGoToolchainInIsStagedAs sentence = `the go toolchain in {string} is staged as {string}`

	// sentenceCommitIsPushed is implemented by Repository.CommitIsPushed.
	sentenceCommitIsPushed sentence = `a commit is pushed`

	// sentenceMergeRequestIsOpenedInto is implemented by Repository.MergeRequestIsOpenedInto.
	sentenceMergeRequestIsOpenedInto sentence = `a merge request is opened into {string}`
)

// The sentences of Engine.
const (
	// sentenceUsingWorkflow is implemented by Engine.UsingWorkflow.
	sentenceUsingWorkflow sentence = `using workflow {glob}`

	// sentenceWorkflowIsStartedOnBranch is implemented by Engine.WorkflowIsStartedOnBranch.
	sentenceWorkflowIsStartedOnBranch sentence = `the workflow is started on the branch`
	// sentenceWorkflowIsStartedOnBranchWithVariables is implemented by Engine.WorkflowIsStartedOnBranch.
	sentenceWorkflowIsStartedOnBranchWithVariables sentence = `the workflow is started on the branch with the variables {table}`

	// sentenceWorkflowIsStartedOnCommit is implemented by Engine.WorkflowIsStartedOnCommit.
	sentenceWorkflowIsStartedOnCommit sentence = `the workflow is started on the commit`
	// sentenceWorkflowIsStartedOnCommitWithVariables is implemented by Engine.WorkflowIsStartedOnCommit.
	sentenceWorkflowIsStartedOnCommitWithVariables sentence = `the workflow is started on the commit with the variables {table}`

	// sentenceUserTriggersJob is implemented by Engine.UserTriggersJob.
	sentenceUserTriggersJob sentence = `a user triggers job {string}`
	// sentenceUserTriggersJobWithVariables is implemented by Engine.UserTriggersJob.
	sentenceUserTriggersJobWithVariables sentence = `a user triggers job {string} with the variables {table}`

	// sentenceWorkflowStatusShouldBe is implemented by Engine.WorkflowStatusShouldBe.
	sentenceWorkflowStatusShouldBe sentence = `the workflow status should be {status}`
	// sentenceWorkflowShouldTakeAtMost is implemented by Engine.WorkflowShouldTakeAtMost.
	sentenceWorkflowShouldTakeAtMost sentence = `the workflow should take at most {duration}`
	// sentenceWorkflowShouldTakeAtLeast is implemented by Engine.WorkflowShouldTakeAtLeast.
	sentenceWorkflowShouldTakeAtLeast sentence = `the workflow should take at least {duration}`
	// sentenceWorkflowShouldHaveAnArtifact is implemented by Engine.WorkflowShouldHaveAnArtifact.
	sentenceWorkflowShouldHaveAnArtifact sentence = `the workflow should have an artifact {string}`
	// sentenceWorkflowShouldHaveTheArtifacts is implemented by Engine.WorkflowShouldHaveTheArtifacts.
	sentenceWorkflowShouldHaveTheArtifacts sentence = `the workflow should have the artifacts {table}`

	// sentenceJobsShouldBe is implemented by Engine.JobsShouldBe.
	sentenceJobsShouldBe sentence = `the jobs should be {table}`
	// sentenceJobsShouldBeExactly is implemented by Engine.JobsShouldBeExactly.
	sentenceJobsShouldBeExactly sentence = `the jobs should be exactly {table}`

	// sentenceJobShouldExist is implemented by Engine.JobShouldExist.
	sentenceJobShouldExist sentence = `job {string} should exist`
	// sentenceNoJobShouldExist is implemented by Engine.NoJobShouldExist.
	sentenceNoJobShouldExist sentence = `no job {string} should exist`
	// sentenceJobStatusShouldBe is implemented by Engine.JobStatusShouldBe.
	sentenceJobStatusShouldBe sentence = `job {string} status should be {status}`
	// sentenceJobShouldTakeAtMost is implemented by Engine.JobShouldTakeAtMost.
	sentenceJobShouldTakeAtMost sentence = `job {string} should take at most {duration}`
	// sentenceJobShouldTakeAtLeast is implemented by Engine.JobShouldTakeAtLeast.
	sentenceJobShouldTakeAtLeast sentence = `job {string} should take at least {duration}`
	// sentenceJobLogShouldContain is implemented by Engine.JobLogShouldContain.
	sentenceJobLogShouldContain sentence = `job {string} log should contain {string}`
	// sentenceJobLogShouldNotContain is implemented by Engine.JobLogShouldNotContain.
	sentenceJobLogShouldNotContain sentence = `job {string} log should not contain {string}`
	// sentenceJobLogShouldMatch is implemented by Engine.JobLogShouldMatch.
	sentenceJobLogShouldMatch sentence = `job {string} log should match {regexp}`
	// sentenceJobLogShouldNotMatch is implemented by Engine.JobLogShouldNotMatch.
	sentenceJobLogShouldNotMatch sentence = `job {string} log should not match {regexp}`
	// sentenceJobShouldHaveAnArtifact is implemented by Engine.JobShouldHaveAnArtifact.
	sentenceJobShouldHaveAnArtifact sentence = `job {string} should have an artifact {string}`
	// sentenceJobShouldHaveTheArtifacts is implemented by Engine.JobShouldHaveTheArtifacts.
	sentenceJobShouldHaveTheArtifacts sentence = `job {string} should have the artifacts {table}`
)

// The sentences of GitEngine.
const (
	// sentenceWorkflowIsStartedOnMergeRequest is implemented by GitEngine.WorkflowIsStartedOnMergeRequest.
	sentenceWorkflowIsStartedOnMergeRequest sentence = `the workflow is started on the merge request`
	// sentenceWorkflowShouldBeTriggered is implemented by GitEngine.WorkflowShouldBeTriggered.
	sentenceWorkflowShouldBeTriggered sentence = `a workflow should be triggered`
	// sentenceNoWorkflowShouldBeTriggered is implemented by GitEngine.NoWorkflowShouldBeTriggered.
	sentenceNoWorkflowShouldBeTriggered sentence = `no workflow should be triggered`
)

// gitBinding declares a sentence of GitEngine, which only the repository's own CI
// carries out, and how it binds on one. With another engine it is bound all the same,
// and fails with ErrNotGitEngine.
type gitBinding struct {
	sentence sentence
	bind     func(service.GitEngine) any
}

// gitBindings are the sentences of GitEngine, each declared once; GitOnly matches them.
var gitBindings = []gitBinding{
	{sentenceWorkflowIsStartedOnMergeRequest, func(g service.GitEngine) any { return g.WorkflowIsStartedOnMergeRequest }},
	{sentenceWorkflowShouldBeTriggered, func(g service.GitEngine) any { return g.WorkflowShouldBeTriggered }},
	{sentenceNoWorkflowShouldBeTriggered, func(g service.GitEngine) any { return g.NoWorkflowShouldBeTriggered }},
}

var gitRegexps = sync.OnceValue(func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(gitBindings))
	for i, gb := range gitBindings {
		out[i] = regexp.MustCompile(gb.sentence.regexp())
	}
	return out
})

// GitOnly reports whether a step's text, without its keyword, is one of the sentences
// only the repository's own CI carries out.
func GitOnly(text string) bool {
	for _, re := range gitRegexps() {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}
