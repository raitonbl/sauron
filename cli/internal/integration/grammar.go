package integration

import "github.com/delfimarime/hecate/cli/pkg/kit/notation"

// Sentence declares one sentence of the language in the placeholder notation, and is
// bound to the workflow method that implements it. Only Hecate binds sentences; the
// providers implement pkg/workflow's methods and never see the grammar.
type Sentence string

// Regexp is the regular expression godog binds.
func (s Sentence) Regexp() string {
	return notation.MustParse(string(s)).Regexp
}

// binder binds the grammar's sentences with the scenario's notation.Binder.
type binder struct {
	*notation.Binder
}

// Bind returns the regular expression of s and a step function that fills and converts
// each value to fn's parameter and calls fn, for sc.Step. fn must match the sentence:
// the grammar's tests check every method.
func (b binder) Bind(s Sentence, fn any) (string, any) {
	return b.MustBind(string(s), fn)
}

// The sentences of Repository.
const (
	// SentenceProject is implemented by Repository.Project.
	SentenceProject Sentence = `the project {string}`
	// SentenceMergeRequestIsOpen is implemented by Repository.MergeRequestIsOpen.
	SentenceMergeRequestIsOpen Sentence = `the merge request {int} is open`
	// SentenceBranch is implemented by Repository.Branch.
	SentenceBranch Sentence = `the branch {string}`
	// SentenceNewBranch is implemented by Repository.NewBranch.
	SentenceNewBranch Sentence = `a new branch {string} based on {string}`
	// SentenceNewBranchMatching is implemented by Repository.NewBranchMatching.
	SentenceNewBranchMatching Sentence = `a new branch matching {glob} based on {string}`

	// SentenceFileIsStagedWith is implemented by Repository.FileIsStagedWith.
	SentenceFileIsStagedWith Sentence = `the file {string} is staged with {docstring}`
	// SentenceNpmPackageVersionIsStagedAs is implemented by Repository.NpmPackageVersionIsStagedAs.
	SentenceNpmPackageVersionIsStagedAs Sentence = `the npm package version is staged as {string}`
	// SentenceNpmPackageVersionInIsStagedAs is implemented by Repository.NpmPackageVersionInIsStagedAs.
	SentenceNpmPackageVersionInIsStagedAs Sentence = `the npm package version in {string} is staged as {string}`
	// SentenceMavenProjectVersionIsStagedAs is implemented by Repository.MavenProjectVersionIsStagedAs.
	SentenceMavenProjectVersionIsStagedAs Sentence = `the maven project version is staged as {string}`
	// SentenceMavenProjectVersionInIsStagedAs is implemented by Repository.MavenProjectVersionInIsStagedAs.
	SentenceMavenProjectVersionInIsStagedAs Sentence = `the maven project version in {string} is staged as {string}`
	// SentenceGoVersionIsStagedAs is implemented by Repository.GoVersionIsStagedAs.
	SentenceGoVersionIsStagedAs Sentence = `the go version is staged as {string}`
	// SentenceGoVersionInIsStagedAs is implemented by Repository.GoVersionInIsStagedAs.
	SentenceGoVersionInIsStagedAs Sentence = `the go version in {string} is staged as {string}`
	// SentenceGoToolchainIsStagedAs is implemented by Repository.GoToolchainIsStagedAs.
	SentenceGoToolchainIsStagedAs Sentence = `the go toolchain is staged as {string}`
	// SentenceGoToolchainInIsStagedAs is implemented by Repository.GoToolchainInIsStagedAs.
	SentenceGoToolchainInIsStagedAs Sentence = `the go toolchain in {string} is staged as {string}`

	// SentenceCommitIsPushed is implemented by Repository.CommitIsPushed.
	SentenceCommitIsPushed Sentence = `a commit is pushed`

	// SentenceMergeRequestIsOpenedInto is implemented by Repository.MergeRequestIsOpenedInto.
	SentenceMergeRequestIsOpenedInto Sentence = `a merge request is opened into {string}`
)

// The sentences of Engine.
const (
	// SentenceUsingWorkflow is implemented by Engine.UsingWorkflow.
	SentenceUsingWorkflow Sentence = `using workflow {string}`

	// SentenceWorkflowIsStartedOnBranch is implemented by Engine.WorkflowIsStartedOnBranch.
	SentenceWorkflowIsStartedOnBranch Sentence = `the workflow is started on the branch`
	// SentenceWorkflowIsStartedOnBranchWithVariables is implemented by Engine.WorkflowIsStartedOnBranchWithVariables.
	SentenceWorkflowIsStartedOnBranchWithVariables Sentence = `the workflow is started on the branch with the variables {table}`

	// SentenceWorkflowIsStartedOnCommit is implemented by Engine.WorkflowIsStartedOnCommit.
	SentenceWorkflowIsStartedOnCommit Sentence = `the workflow is started on the commit`
	// SentenceWorkflowIsStartedOnCommitWithVariables is implemented by Engine.WorkflowIsStartedOnCommitWithVariables.
	SentenceWorkflowIsStartedOnCommitWithVariables Sentence = `the workflow is started on the commit with the variables {table}`

	// SentenceUserTriggersJob is implemented by Engine.UserTriggersJob.
	SentenceUserTriggersJob Sentence = `a user triggers job {string}`
	// SentenceUserTriggersJobWithVariables is implemented by Engine.UserTriggersJobWithVariables.
	SentenceUserTriggersJobWithVariables Sentence = `a user triggers job {string} with the variables {table}`

	// SentenceWorkflowStatusShouldBe is implemented by Engine.WorkflowStatusShouldBe.
	SentenceWorkflowStatusShouldBe Sentence = `the workflow status should be {status}`
	// SentenceWorkflowShouldTakeAtMost is implemented by Engine.WorkflowShouldTakeAtMost.
	SentenceWorkflowShouldTakeAtMost Sentence = `the workflow should take at most {duration}`
	// SentenceWorkflowShouldTakeAtLeast is implemented by Engine.WorkflowShouldTakeAtLeast.
	SentenceWorkflowShouldTakeAtLeast Sentence = `the workflow should take at least {duration}`
	// SentenceWorkflowShouldHaveAnArtifact is implemented by Engine.WorkflowShouldHaveAnArtifact.
	SentenceWorkflowShouldHaveAnArtifact Sentence = `the workflow should have an artifact {string}`
	// SentenceWorkflowShouldHaveTheArtifacts is implemented by Engine.WorkflowShouldHaveTheArtifacts.
	SentenceWorkflowShouldHaveTheArtifacts Sentence = `the workflow should have the artifacts {table}`

	// SentenceJobsShouldBe is implemented by Engine.JobsShouldBe.
	SentenceJobsShouldBe Sentence = `the jobs should be {table}`
	// SentenceJobsShouldBeExactly is implemented by Engine.JobsShouldBeExactly.
	SentenceJobsShouldBeExactly Sentence = `the jobs should be exactly {table}`

	// SentenceJobShouldExist is implemented by Engine.JobShouldExist.
	SentenceJobShouldExist Sentence = `job {string} should exist`
	// SentenceJobStatusShouldBe is implemented by Engine.JobStatusShouldBe.
	SentenceJobStatusShouldBe Sentence = `job {string} status should be {status}`
	// SentenceJobShouldTakeAtMost is implemented by Engine.JobShouldTakeAtMost.
	SentenceJobShouldTakeAtMost Sentence = `job {string} should take at most {duration}`
	// SentenceJobShouldTakeAtLeast is implemented by Engine.JobShouldTakeAtLeast.
	SentenceJobShouldTakeAtLeast Sentence = `job {string} should take at least {duration}`
	// SentenceJobLogShouldContain is implemented by Engine.JobLogShouldContain.
	SentenceJobLogShouldContain Sentence = `job {string} log should contain {string}`
	// SentenceJobLogShouldMatch is implemented by Engine.JobLogShouldMatch.
	SentenceJobLogShouldMatch Sentence = `job {string} log should match {regexp}`
	// SentenceJobShouldHaveAnArtifact is implemented by Engine.JobShouldHaveAnArtifact.
	SentenceJobShouldHaveAnArtifact Sentence = `job {string} should have an artifact {string}`
	// SentenceJobShouldHaveTheArtifacts is implemented by Engine.JobShouldHaveTheArtifacts.
	SentenceJobShouldHaveTheArtifacts Sentence = `job {string} should have the artifacts {table}`
)

// The sentences of NegatedEngine.
const (
	// SentenceNoJobShouldExist is implemented by NegatedEngine.JobShouldExist.
	SentenceNoJobShouldExist Sentence = `no job {string} should exist`
	// SentenceJobLogShouldNotContain is implemented by NegatedEngine.JobLogShouldContain.
	SentenceJobLogShouldNotContain Sentence = `job {string} log should not contain {string}`
	// SentenceJobLogShouldNotMatch is implemented by NegatedEngine.JobLogShouldMatch.
	SentenceJobLogShouldNotMatch Sentence = `job {string} log should not match {regexp}`
)

// The sentences of GitEngine and NegatedGitEngine.
const (
	// SentenceWorkflowIsStartedOnMergeRequest is implemented by GitEngine.WorkflowIsStartedOnMergeRequest.
	SentenceWorkflowIsStartedOnMergeRequest Sentence = `the workflow is started on the merge request`
	// SentenceWorkflowShouldBeTriggered is implemented by GitEngine.WorkflowShouldBeTriggered.
	SentenceWorkflowShouldBeTriggered Sentence = `a workflow should be triggered`
	// SentenceNoWorkflowShouldBeTriggered is implemented by
	// NegatedGitEngine.WorkflowShouldBeTriggered.
	SentenceNoWorkflowShouldBeTriggered Sentence = `no workflow should be triggered`
)
