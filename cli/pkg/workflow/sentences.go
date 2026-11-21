package workflow

// Sentence is the godog regular expression of one sentence of the language.
type Sentence string

// The fragments every sentence is built from.
const (
	// quoted is a double-quoted value, captured without its quotes.
	quoted = `"((?:[^"\\]|\\.)*)"`
	// number is a bare number, such as a merge request id.
	number = `(\d+)`
	// status is an upper case status, such as SUCCEEDED.
	status = `([A-Z_]+)`
	// duration is a duration in Go syntax, such as 90s, 20m or 1h30m.
	duration = `(\d[\d.a-zµ]*)`
	// within is the optional timeout of an action or an expectation.
	within = `(?:, within \d[\d.a-zµ]*)?`
	// onceAvailableWithin is the optional wait of a manual job's trigger.
	onceAvailableWithin = `(?: once available within \d[\d.a-zµ]*)?`
	// withParameters is the optional parameters table of an action.
	withParameters = `(?: with parameters:)?`
)

// The sentences of Repository.
const (
	// SentenceProject is implemented by Repository.Project.
	SentenceProject Sentence = `^the project ` + quoted + `$`
	// SentenceMergeRequestIsOpen is implemented by Repository.MergeRequestIsOpen.
	SentenceMergeRequestIsOpen Sentence = `^the merge request ` + number + ` is open$`
	// SentenceBranch is implemented by Repository.Branch.
	SentenceBranch Sentence = `^the branch ` + quoted + `$`
	// SentenceNewBranch is implemented by Repository.NewBranch.
	SentenceNewBranch Sentence = `^a new branch ` + quoted + ` based on ` + quoted + `$`
	// SentenceNewBranchMatching is implemented by Repository.NewBranchMatching.
	SentenceNewBranchMatching Sentence = `^a new branch matching ` + quoted + ` based on ` + quoted + `$`

	// SentenceFileIsStagedWith is implemented by Repository.FileIsStagedWith.
	SentenceFileIsStagedWith Sentence = `^the file ` + quoted + ` is staged with:$`
	// SentenceNpmPackageVersionIsStagedAs is implemented by Repository.NpmPackageVersionIsStagedAs.
	SentenceNpmPackageVersionIsStagedAs Sentence = `^the npm package version is staged as ` + quoted + `$`
	// SentenceNpmPackageVersionInIsStagedAs is implemented by Repository.NpmPackageVersionInIsStagedAs.
	SentenceNpmPackageVersionInIsStagedAs Sentence = `^the npm package version in ` + quoted + ` is staged as ` + quoted + `$`
	// SentenceMavenProjectVersionIsStagedAs is implemented by Repository.MavenProjectVersionIsStagedAs.
	SentenceMavenProjectVersionIsStagedAs Sentence = `^the maven project version is staged as ` + quoted + `$`
	// SentenceMavenProjectVersionInIsStagedAs is implemented by Repository.MavenProjectVersionInIsStagedAs.
	SentenceMavenProjectVersionInIsStagedAs Sentence = `^the maven project version in ` + quoted + ` is staged as ` + quoted + `$`
	// SentenceGoVersionIsStagedAs is implemented by Repository.GoVersionIsStagedAs.
	SentenceGoVersionIsStagedAs Sentence = `^the go version is staged as ` + quoted + `$`
	// SentenceGoVersionInIsStagedAs is implemented by Repository.GoVersionInIsStagedAs.
	SentenceGoVersionInIsStagedAs Sentence = `^the go version in ` + quoted + ` is staged as ` + quoted + `$`
	// SentenceGoToolchainIsStagedAs is implemented by Repository.GoToolchainIsStagedAs.
	SentenceGoToolchainIsStagedAs Sentence = `^the go toolchain is staged as ` + quoted + `$`
	// SentenceGoToolchainInIsStagedAs is implemented by Repository.GoToolchainInIsStagedAs.
	SentenceGoToolchainInIsStagedAs Sentence = `^the go toolchain in ` + quoted + ` is staged as ` + quoted + `$`

	// SentenceCommitIsPushed is implemented by Repository.CommitIsPushed.
	SentenceCommitIsPushed Sentence = `^a commit is pushed` + within + withParameters + `$`
	// SentenceMergeRequestIsOpenedInto is implemented by Repository.MergeRequestIsOpenedInto.
	SentenceMergeRequestIsOpenedInto Sentence = `^a merge request is opened into ` + quoted + within + withParameters + `$`
)

// SentenceWorkflowEngine is implemented by Hecate itself, not by an adapter: it picks
// the engine of the scenario from the configuration.
const SentenceWorkflowEngine Sentence = `^the workflow engine ` + quoted + `$`

// The sentences of Engine.
const (
	// SentenceUsingWorkflow is implemented by Engine.UsingWorkflow.
	SentenceUsingWorkflow Sentence = `^using workflow ` + quoted + `$`

	// SentenceWorkflowIsStartedOnBranch is implemented by Engine.WorkflowIsStartedOnBranch.
	SentenceWorkflowIsStartedOnBranch Sentence = `^the workflow is started on the branch` + within + withParameters + `$`
	// SentenceWorkflowIsStartedOnCommit is implemented by Engine.WorkflowIsStartedOnCommit.
	SentenceWorkflowIsStartedOnCommit Sentence = `^the workflow is started on the commit` + within + withParameters + `$`
	// SentenceUserTriggersJob is implemented by Engine.UserTriggersJob.
	SentenceUserTriggersJob Sentence = `^a user triggers job ` + quoted + onceAvailableWithin + withParameters + `$`

	// SentenceWorkflowStatusShouldBe is implemented by Engine.WorkflowStatusShouldBe.
	SentenceWorkflowStatusShouldBe Sentence = `^the workflow status should be ` + status + within + `$`
	// SentenceWorkflowShouldTakeAtMost is implemented by Engine.WorkflowShouldTakeAtMost.
	SentenceWorkflowShouldTakeAtMost Sentence = `^the workflow should take at most ` + duration + within + `$`
	// SentenceWorkflowShouldTakeAtLeast is implemented by Engine.WorkflowShouldTakeAtLeast.
	SentenceWorkflowShouldTakeAtLeast Sentence = `^the workflow should take at least ` + duration + within + `$`
	// SentenceWorkflowShouldHaveAnArtifact is implemented by Engine.WorkflowShouldHaveAnArtifact.
	SentenceWorkflowShouldHaveAnArtifact Sentence = `^the workflow should have an artifact ` + quoted + within + `$`
	// SentenceWorkflowShouldHaveTheArtifacts is implemented by Engine.WorkflowShouldHaveTheArtifacts.
	SentenceWorkflowShouldHaveTheArtifacts Sentence = `^the workflow should have the artifacts` + within + `:$`

	// SentenceJobsShouldBe is implemented by Engine.JobsShouldBe.
	SentenceJobsShouldBe Sentence = `^the jobs should be` + within + `:$`
	// SentenceJobsShouldBeExactly is implemented by Engine.JobsShouldBeExactly.
	SentenceJobsShouldBeExactly Sentence = `^the jobs should be exactly` + within + `:$`

	// SentenceJobShouldExist is implemented by Engine.JobShouldExist.
	SentenceJobShouldExist Sentence = `^job ` + quoted + ` should exist` + within + `$`
	// SentenceJobStatusShouldBe is implemented by Engine.JobStatusShouldBe.
	SentenceJobStatusShouldBe Sentence = `^job ` + quoted + ` status should be ` + status + within + `$`
	// SentenceJobShouldTakeAtMost is implemented by Engine.JobShouldTakeAtMost.
	SentenceJobShouldTakeAtMost Sentence = `^job ` + quoted + ` should take at most ` + duration + within + `$`
	// SentenceJobShouldTakeAtLeast is implemented by Engine.JobShouldTakeAtLeast.
	SentenceJobShouldTakeAtLeast Sentence = `^job ` + quoted + ` should take at least ` + duration + within + `$`
	// SentenceJobLogShouldContain is implemented by Engine.JobLogShouldContain.
	SentenceJobLogShouldContain Sentence = `^job ` + quoted + ` log should contain ` + quoted + within + `$`
	// SentenceJobLogShouldMatch is implemented by Engine.JobLogShouldMatch.
	SentenceJobLogShouldMatch Sentence = `^job ` + quoted + ` log should match ` + quoted + within + `$`
	// SentenceJobShouldHaveAnArtifact is implemented by Engine.JobShouldHaveAnArtifact.
	SentenceJobShouldHaveAnArtifact Sentence = `^job ` + quoted + ` should have an artifact ` + quoted + within + `$`
	// SentenceJobShouldHaveTheArtifacts is implemented by Engine.JobShouldHaveTheArtifacts.
	SentenceJobShouldHaveTheArtifacts Sentence = `^job ` + quoted + ` should have the artifacts` + within + `:$`
)

// The sentences of NegatedEngine.
const (
	// SentenceNoJobShouldExist is implemented by NegatedEngine.JobShouldExist.
	SentenceNoJobShouldExist Sentence = `^no job ` + quoted + ` should exist` + within + `$`
	// SentenceJobLogShouldNotContain is implemented by NegatedEngine.JobLogShouldContain.
	SentenceJobLogShouldNotContain Sentence = `^job ` + quoted + ` log should not contain ` + quoted + within + `$`
	// SentenceJobLogShouldNotMatch is implemented by NegatedEngine.JobLogShouldMatch.
	SentenceJobLogShouldNotMatch Sentence = `^job ` + quoted + ` log should not match ` + quoted + within + `$`
)

// The sentences of GitEngine and NegatedGitEngine.
const (
	// SentenceWorkflowIsStartedOnMergeRequest is implemented by
	// GitEngine.WorkflowIsStartedOnMergeRequest.
	SentenceWorkflowIsStartedOnMergeRequest Sentence = `^the workflow is started on the merge request` + within + withParameters + `$`
	// SentenceWorkflowShouldBeTriggered is implemented by GitEngine.WorkflowShouldBeTriggered.
	SentenceWorkflowShouldBeTriggered Sentence = `^a workflow should be triggered` + within + `$`
	// SentenceNoWorkflowShouldBeTriggered is implemented by
	// NegatedGitEngine.WorkflowShouldBeTriggered.
	SentenceNoWorkflowShouldBeTriggered Sentence = `^no workflow should be triggered` + within + `$`
)
