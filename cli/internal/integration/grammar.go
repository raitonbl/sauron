package integration

// Sentence is the godog regular expression of one sentence of the language, bound to
// the workflow method that implements it. Only Hecate binds sentences; the providers
// implement pkg/workflow's methods and never see the grammar.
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
	// withParameters introduces the parameters table of an action. An action whose
	// table is optional has two sentences, one without it and one with it: godog calls
	// a step function only with as many arguments as the step has, so each form binds
	// a function of its own.
	withParameters = ` with parameters:`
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

	// SentenceCommitIsPushed is implemented by Repository.CommitIsPushed, with no parameters table.
	SentenceCommitIsPushed Sentence = `^a commit is pushed` + `$`
	// SentenceCommitIsPushedWithParameters is implemented by Repository.CommitIsPushed, with its parameters table.
	SentenceCommitIsPushedWithParameters Sentence = `^a commit is pushed` + withParameters + `$`

	// SentenceMergeRequestIsOpenedInto is implemented by Repository.MergeRequestIsOpenedInto, with no parameters table.
	SentenceMergeRequestIsOpenedInto Sentence = `^a merge request is opened into ` + quoted + `$`
	// SentenceMergeRequestIsOpenedIntoWithParameters is implemented by Repository.MergeRequestIsOpenedInto, with its parameters table.
	SentenceMergeRequestIsOpenedIntoWithParameters Sentence = `^a merge request is opened into ` + quoted + withParameters + `$`
)

// The sentences of Engine.
const (
	// SentenceUsingWorkflow is implemented by Engine.UsingWorkflow.
	SentenceUsingWorkflow Sentence = `^using workflow ` + quoted + `$`

	// SentenceWorkflowIsStartedOnBranch is implemented by Engine.WorkflowIsStartedOnBranch, with no parameters table.
	SentenceWorkflowIsStartedOnBranch Sentence = `^the workflow is started on the branch` + `$`
	// SentenceWorkflowIsStartedOnBranchWithParameters is implemented by Engine.WorkflowIsStartedOnBranch, with its parameters table.
	SentenceWorkflowIsStartedOnBranchWithParameters Sentence = `^the workflow is started on the branch` + withParameters + `$`

	// SentenceWorkflowIsStartedOnCommit is implemented by Engine.WorkflowIsStartedOnCommit, with no parameters table.
	SentenceWorkflowIsStartedOnCommit Sentence = `^the workflow is started on the commit` + `$`
	// SentenceWorkflowIsStartedOnCommitWithParameters is implemented by Engine.WorkflowIsStartedOnCommit, with its parameters table.
	SentenceWorkflowIsStartedOnCommitWithParameters Sentence = `^the workflow is started on the commit` + withParameters + `$`

	// SentenceUserTriggersJob is implemented by Engine.UserTriggersJob, with no parameters table.
	SentenceUserTriggersJob Sentence = `^a user triggers job ` + quoted + `$`
	// SentenceUserTriggersJobWithParameters is implemented by Engine.UserTriggersJob, with its parameters table.
	SentenceUserTriggersJobWithParameters Sentence = `^a user triggers job ` + quoted + withParameters + `$`

	// SentenceWorkflowStatusShouldBe is implemented by Engine.WorkflowStatusShouldBe.
	SentenceWorkflowStatusShouldBe Sentence = `^the workflow status should be ` + status + `$`
	// SentenceWorkflowShouldTakeAtMost is implemented by Engine.WorkflowShouldTakeAtMost.
	SentenceWorkflowShouldTakeAtMost Sentence = `^the workflow should take at most ` + duration + `$`
	// SentenceWorkflowShouldTakeAtLeast is implemented by Engine.WorkflowShouldTakeAtLeast.
	SentenceWorkflowShouldTakeAtLeast Sentence = `^the workflow should take at least ` + duration + `$`
	// SentenceWorkflowShouldHaveAnArtifact is implemented by Engine.WorkflowShouldHaveAnArtifact.
	SentenceWorkflowShouldHaveAnArtifact Sentence = `^the workflow should have an artifact ` + quoted + `$`
	// SentenceWorkflowShouldHaveTheArtifacts is implemented by Engine.WorkflowShouldHaveTheArtifacts.
	SentenceWorkflowShouldHaveTheArtifacts Sentence = `^the workflow should have the artifacts` + `:$`

	// SentenceJobsShouldBe is implemented by Engine.JobsShouldBe.
	SentenceJobsShouldBe Sentence = `^the jobs should be` + `:$`
	// SentenceJobsShouldBeExactly is implemented by Engine.JobsShouldBeExactly.
	SentenceJobsShouldBeExactly Sentence = `^the jobs should be exactly` + `:$`

	// SentenceJobShouldExist is implemented by Engine.JobShouldExist.
	SentenceJobShouldExist Sentence = `^job ` + quoted + ` should exist` + `$`
	// SentenceJobStatusShouldBe is implemented by Engine.JobStatusShouldBe.
	SentenceJobStatusShouldBe Sentence = `^job ` + quoted + ` status should be ` + status + `$`
	// SentenceJobShouldTakeAtMost is implemented by Engine.JobShouldTakeAtMost.
	SentenceJobShouldTakeAtMost Sentence = `^job ` + quoted + ` should take at most ` + duration + `$`
	// SentenceJobShouldTakeAtLeast is implemented by Engine.JobShouldTakeAtLeast.
	SentenceJobShouldTakeAtLeast Sentence = `^job ` + quoted + ` should take at least ` + duration + `$`
	// SentenceJobLogShouldContain is implemented by Engine.JobLogShouldContain.
	SentenceJobLogShouldContain Sentence = `^job ` + quoted + ` log should contain ` + quoted + `$`
	// SentenceJobLogShouldMatch is implemented by Engine.JobLogShouldMatch.
	SentenceJobLogShouldMatch Sentence = `^job ` + quoted + ` log should match ` + quoted + `$`
	// SentenceJobShouldHaveAnArtifact is implemented by Engine.JobShouldHaveAnArtifact.
	SentenceJobShouldHaveAnArtifact Sentence = `^job ` + quoted + ` should have an artifact ` + quoted + `$`
	// SentenceJobShouldHaveTheArtifacts is implemented by Engine.JobShouldHaveTheArtifacts.
	SentenceJobShouldHaveTheArtifacts Sentence = `^job ` + quoted + ` should have the artifacts` + `:$`
)

// The sentences of NegatedEngine.
const (
	// SentenceNoJobShouldExist is implemented by NegatedEngine.JobShouldExist.
	SentenceNoJobShouldExist Sentence = `^no job ` + quoted + ` should exist` + `$`
	// SentenceJobLogShouldNotContain is implemented by NegatedEngine.JobLogShouldContain.
	SentenceJobLogShouldNotContain Sentence = `^job ` + quoted + ` log should not contain ` + quoted + `$`
	// SentenceJobLogShouldNotMatch is implemented by NegatedEngine.JobLogShouldMatch.
	SentenceJobLogShouldNotMatch Sentence = `^job ` + quoted + ` log should not match ` + quoted + `$`
)

// The sentences of GitEngine and NegatedGitEngine.
const (
	// SentenceWorkflowIsStartedOnMergeRequest is implemented by GitEngine.WorkflowIsStartedOnMergeRequest, with no parameters table.
	SentenceWorkflowIsStartedOnMergeRequest Sentence = `^the workflow is started on the merge request` + `$`
	// SentenceWorkflowIsStartedOnMergeRequestWithParameters is implemented by GitEngine.WorkflowIsStartedOnMergeRequest, with its parameters table.
	SentenceWorkflowIsStartedOnMergeRequestWithParameters Sentence = `^the workflow is started on the merge request` + withParameters + `$`
	// SentenceWorkflowShouldBeTriggered is implemented by GitEngine.WorkflowShouldBeTriggered.
	SentenceWorkflowShouldBeTriggered Sentence = `^a workflow should be triggered` + `$`
	// SentenceNoWorkflowShouldBeTriggered is implemented by
	// NegatedGitEngine.WorkflowShouldBeTriggered.
	SentenceNoWorkflowShouldBeTriggered Sentence = `^no workflow should be triggered` + `$`
)
