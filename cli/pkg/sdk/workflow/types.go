package workflow

// Status is the status of a workflow or a job, the same on every service.
type Status string

const (
	StatusPending   Status = "PENDING"
	StatusRunning   Status = "RUNNING"
	StatusWaiting   Status = "WAITING"
	StatusSucceeded Status = "SUCCEEDED"
	StatusFailed    Status = "FAILED"
	StatusCanceled  Status = "CANCELED"
	StatusSkipped   Status = "SKIPPED"
)

// StartMode says how a job starts.
type StartMode string

const (
	StartAuto   StartMode = "AUTO"
	StartManual StartMode = "MANUAL"
)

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

// The sentences of GitAPI.
const (
	// SentenceMergeRequestIsOpen is implemented by GitAPI.MergeRequestIsOpen.
	SentenceMergeRequestIsOpen Sentence = `^the merge request ` + number + ` is open$`

	// SentenceFileIsStagedWith is implemented by GitAPI.FileIsStagedWith.
	SentenceFileIsStagedWith Sentence = `^the file ` + quoted + ` is staged with:$`
	// SentenceNpmPackageVersionIsStagedAs is implemented by GitAPI.NpmPackageVersionIsStagedAs.
	SentenceNpmPackageVersionIsStagedAs Sentence = `^the npm package version is staged as ` + quoted + `$`
	// SentenceNpmPackageVersionInIsStagedAs is implemented by GitAPI.NpmPackageVersionInIsStagedAs.
	SentenceNpmPackageVersionInIsStagedAs Sentence = `^the npm package version in ` + quoted + ` is staged as ` + quoted + `$`
	// SentenceMavenProjectVersionIsStagedAs is implemented by GitAPI.MavenProjectVersionIsStagedAs.
	SentenceMavenProjectVersionIsStagedAs Sentence = `^the maven project version is staged as ` + quoted + `$`
	// SentenceMavenProjectVersionInIsStagedAs is implemented by GitAPI.MavenProjectVersionInIsStagedAs.
	SentenceMavenProjectVersionInIsStagedAs Sentence = `^the maven project version in ` + quoted + ` is staged as ` + quoted + `$`

	// SentenceMergeRequestIsOpenedFromBranch is implemented by GitAPI.MergeRequestIsOpenedFromBranch.
	SentenceMergeRequestIsOpenedFromBranch Sentence = `^a merge request is opened from ` + quoted + ` into ` + quoted + within + withParameters + `$`
	// SentenceMergeRequestIsOpenedFromNewBranch is implemented by GitAPI.MergeRequestIsOpenedFromNewBranch.
	SentenceMergeRequestIsOpenedFromNewBranch Sentence = `^a merge request is opened from a new branch ` + quoted + ` based on ` + quoted + ` into ` + quoted + within + withParameters + `$`
	// SentenceMergeRequestIsOpenedFromNewBranchMatching is implemented by
	// GitAPI.MergeRequestIsOpenedFromNewBranchMatching.
	SentenceMergeRequestIsOpenedFromNewBranchMatching Sentence = `^a merge request is opened from a new branch matching ` + quoted + ` based on ` + quoted + ` into ` + quoted + within + withParameters + `$`
	// SentenceCommitIsPushedToBranch is implemented by GitAPI.CommitIsPushedToBranch.
	SentenceCommitIsPushedToBranch Sentence = `^a commit is pushed to ` + quoted + within + withParameters + `$`
	// SentenceCommitIsPushedToNewBranch is implemented by GitAPI.CommitIsPushedToNewBranch.
	SentenceCommitIsPushedToNewBranch Sentence = `^a commit is pushed to a new branch ` + quoted + ` based on ` + quoted + within + withParameters + `$`
	// SentenceCommitIsPushedToNewBranchMatching is implemented by GitAPI.CommitIsPushedToNewBranchMatching.
	SentenceCommitIsPushedToNewBranchMatching Sentence = `^a commit is pushed to a new branch matching ` + quoted + ` based on ` + quoted + within + withParameters + `$`
	// SentenceCommitIsPushedToMergeRequest is implemented by GitAPI.CommitIsPushedToMergeRequest.
	SentenceCommitIsPushedToMergeRequest Sentence = `^a commit is pushed to the merge request` + within + withParameters + `$`
)

// The sentences of WorkflowAPI.
const (
	// SentenceProject is implemented by WorkflowAPI.Project.
	SentenceProject Sentence = `^the project ` + quoted + ` on service ` + quoted + `$`
	// SentenceUsingWorkflow is implemented by WorkflowAPI.UsingWorkflow.
	SentenceUsingWorkflow Sentence = `^using workflow ` + quoted + `$`

	// SentenceWorkflowIsSubmitted is implemented by WorkflowAPI.WorkflowIsSubmitted.
	SentenceWorkflowIsSubmitted Sentence = `^the workflow is submitted` + within + withParameters + `$`
	// SentenceUserTriggersJob is implemented by WorkflowAPI.UserTriggersJob.
	SentenceUserTriggersJob Sentence = `^a user triggers job ` + quoted + onceAvailableWithin + withParameters + `$`
	// SentenceNewWorkflowIsRequestedForMergeRequest is implemented by
	// WorkflowAPI.NewWorkflowIsRequestedForMergeRequest.
	SentenceNewWorkflowIsRequestedForMergeRequest Sentence = `^a new workflow is requested for the merge request` + within + withParameters + `$`

	// SentenceWorkflowShouldBeTriggered is implemented by WorkflowAPI.WorkflowShouldBeTriggered.
	SentenceWorkflowShouldBeTriggered Sentence = `^a workflow should be triggered` + within + `$`
	// SentenceWorkflowStatusShouldBe is implemented by WorkflowAPI.WorkflowStatusShouldBe.
	SentenceWorkflowStatusShouldBe Sentence = `^the workflow status should be ` + status + within + `$`
	// SentenceWorkflowShouldTakeAtMost is implemented by WorkflowAPI.WorkflowShouldTakeAtMost.
	SentenceWorkflowShouldTakeAtMost Sentence = `^the workflow should take at most ` + duration + within + `$`
	// SentenceWorkflowShouldTakeAtLeast is implemented by WorkflowAPI.WorkflowShouldTakeAtLeast.
	SentenceWorkflowShouldTakeAtLeast Sentence = `^the workflow should take at least ` + duration + within + `$`
	// SentenceWorkflowShouldHaveAnArtifact is implemented by WorkflowAPI.WorkflowShouldHaveAnArtifact.
	SentenceWorkflowShouldHaveAnArtifact Sentence = `^the workflow should have an artifact ` + quoted + within + `$`
	// SentenceWorkflowShouldHaveTheArtifacts is implemented by WorkflowAPI.WorkflowShouldHaveTheArtifacts.
	SentenceWorkflowShouldHaveTheArtifacts Sentence = `^the workflow should have the artifacts` + within + `:$`

	// SentenceJobsShouldBe is implemented by WorkflowAPI.JobsShouldBe.
	SentenceJobsShouldBe Sentence = `^the jobs should be` + within + `:$`
	// SentenceJobsShouldBeExactly is implemented by WorkflowAPI.JobsShouldBeExactly.
	SentenceJobsShouldBeExactly Sentence = `^the jobs should be exactly` + within + `:$`

	// SentenceJobShouldExist is implemented by WorkflowAPI.JobShouldExist.
	SentenceJobShouldExist Sentence = `^job ` + quoted + ` should exist` + within + `$`
	// SentenceJobStatusShouldBe is implemented by WorkflowAPI.JobStatusShouldBe.
	SentenceJobStatusShouldBe Sentence = `^job ` + quoted + ` status should be ` + status + within + `$`
	// SentenceJobShouldTakeAtMost is implemented by WorkflowAPI.JobShouldTakeAtMost.
	SentenceJobShouldTakeAtMost Sentence = `^job ` + quoted + ` should take at most ` + duration + within + `$`
	// SentenceJobShouldTakeAtLeast is implemented by WorkflowAPI.JobShouldTakeAtLeast.
	SentenceJobShouldTakeAtLeast Sentence = `^job ` + quoted + ` should take at least ` + duration + within + `$`
	// SentenceJobLogShouldContain is implemented by WorkflowAPI.JobLogShouldContain.
	SentenceJobLogShouldContain Sentence = `^job ` + quoted + ` log should contain ` + quoted + within + `$`
	// SentenceJobLogShouldMatch is implemented by WorkflowAPI.JobLogShouldMatch.
	SentenceJobLogShouldMatch Sentence = `^job ` + quoted + ` log should match ` + quoted + within + `$`
	// SentenceJobShouldHaveAnArtifact is implemented by WorkflowAPI.JobShouldHaveAnArtifact.
	SentenceJobShouldHaveAnArtifact Sentence = `^job ` + quoted + ` should have an artifact ` + quoted + within + `$`
	// SentenceJobShouldHaveTheArtifacts is implemented by WorkflowAPI.JobShouldHaveTheArtifacts.
	SentenceJobShouldHaveTheArtifacts Sentence = `^job ` + quoted + ` should have the artifacts` + within + `:$`
)

// The sentences of NegatedWorkflowAPI.
const (
	// SentenceNoWorkflowShouldBeTriggered is implemented by
	// NegatedWorkflowAPI.WorkflowShouldBeTriggered.
	SentenceNoWorkflowShouldBeTriggered Sentence = `^no workflow should be triggered` + within + `$`
	// SentenceNoJobShouldExist is implemented by NegatedWorkflowAPI.JobShouldExist.
	SentenceNoJobShouldExist Sentence = `^no job ` + quoted + ` should exist` + within + `$`
	// SentenceJobLogShouldNotContain is implemented by NegatedWorkflowAPI.JobLogShouldContain.
	SentenceJobLogShouldNotContain Sentence = `^job ` + quoted + ` log should not contain ` + quoted + within + `$`
	// SentenceJobLogShouldNotMatch is implemented by NegatedWorkflowAPI.JobLogShouldMatch.
	SentenceJobLogShouldNotMatch Sentence = `^job ` + quoted + ` log should not match ` + quoted + within + `$`
)
