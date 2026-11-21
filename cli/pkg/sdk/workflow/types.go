package workflow

import (
	"errors"
	"fmt"

	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin/table"
)

var (
	// ErrUnknownStatus is returned when a sentence names a status Hecate does not have.
	ErrUnknownStatus = errors.New("workflow: unknown status")
	// ErrUnknownStartMode is returned when a sentence names a start mode Hecate does not have.
	ErrUnknownStartMode = errors.New("workflow: unknown start mode")
	// ErrUnexpectedStatus is returned when a workflow or job reached a status from which
	// the expected one can no longer come.
	ErrUnexpectedStatus = errors.New("workflow: unexpected status")
)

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

// IsFinal reports whether a workflow or job with this status has stopped for good:
// SUCCEEDED, FAILED, CANCELED or SKIPPED. A watch that meets a final status other
// than the one it expects fails at once.
//
// WAITING is not final, but nothing moves it but a user: a watch for a final status
// that meets it fails at once too, since the automation will never move on.
func (s Status) IsFinal() bool {
	switch s {
	case StatusSucceeded, StatusFailed, StatusCanceled, StatusSkipped:
		return true
	default:
		return false
	}
}

// ParseStatus returns the Status a sentence names, such as SUCCEEDED.
func ParseStatus(s string) (Status, error) {
	switch st := Status(s); st {
	case StatusPending, StatusRunning, StatusWaiting, StatusSucceeded, StatusFailed, StatusCanceled, StatusSkipped:
		return st, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnknownStatus, s)
	}
}

// Reached reports whether a workflow or job seen with status got satisfies the
// expected status want, as the language reference defines it:
//
//   - got is want: it holds, even for a status that is not final;
//   - got is final and is not want: it never will, so it fails at once;
//   - got is WAITING and want is not: only a user moves it on, so it fails at once;
//   - otherwise it may still come: keep watching.
func Reached(got, want Status) (bool, error) {
	switch {
	case got == want:
		return true, nil
	case got.IsFinal():
		return false, fmt.Errorf("%w: ended %s, expected %s", ErrUnexpectedStatus, got, want)
	case got == StatusWaiting:
		return false, fmt.Errorf("%w: %s, waiting for a user, expected %s", ErrUnexpectedStatus, got, want)
	default:
		return false, nil
	}
}

// StartMode says how a job starts.
type StartMode string

const (
	StartAuto   StartMode = "AUTO"
	StartManual StartMode = "MANUAL"
)

// ParseStartMode returns the StartMode a jobs table names, AUTO or MANUAL.
func ParseStartMode(s string) (StartMode, error) {
	switch m := StartMode(s); m {
	case StartAuto, StartManual:
		return m, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnknownStartMode, s)
	}
}

// The columns of the sentence tables, as the language reference names them.
const (
	ColumnName      = "name"
	ColumnValue     = "value"
	ColumnArtifact  = "artifact"
	ColumnRunsAfter = "runs after"
	ColumnStage     = "stage"
	ColumnStart     = "start"
	ColumnStatus    = "status"
)

// The tables of the language: the columns each may have. An adapter reads a
// sentence's table with table.Read(t, JobsTable...).
var (
	// ParametersTable is the `with parameters:` table of an action.
	ParametersTable = []table.Column{{Name: ColumnName, Required: true}, {Name: ColumnValue}}
	// ArtifactsTable is the table of the `should have the artifacts:` expectations.
	ArtifactsTable = []table.Column{{Name: ColumnArtifact, Required: true}}
	// JobsTable is the table of the `the jobs should be:` expectations. Only name is
	// required, and an empty cell is not checked.
	JobsTable = []table.Column{
		{Name: ColumnName, Required: true},
		{Name: ColumnRunsAfter},
		{Name: ColumnStage},
		{Name: ColumnStart},
		{Name: ColumnStatus},
	}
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
	// SentenceBranch is implemented by GitAPI.Branch.
	SentenceBranch Sentence = `^the branch ` + quoted + `$`
	// SentenceNewBranch is implemented by GitAPI.NewBranch.
	SentenceNewBranch Sentence = `^a new branch ` + quoted + ` based on ` + quoted + `$`
	// SentenceNewBranchMatching is implemented by GitAPI.NewBranchMatching.
	SentenceNewBranchMatching Sentence = `^a new branch matching ` + quoted + ` based on ` + quoted + `$`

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
	// SentenceGoVersionIsStagedAs is implemented by GitAPI.GoVersionIsStagedAs.
	SentenceGoVersionIsStagedAs Sentence = `^the go version is staged as ` + quoted + `$`
	// SentenceGoVersionInIsStagedAs is implemented by GitAPI.GoVersionInIsStagedAs.
	SentenceGoVersionInIsStagedAs Sentence = `^the go version in ` + quoted + ` is staged as ` + quoted + `$`
	// SentenceGoToolchainIsStagedAs is implemented by GitAPI.GoToolchainIsStagedAs.
	SentenceGoToolchainIsStagedAs Sentence = `^the go toolchain is staged as ` + quoted + `$`
	// SentenceGoToolchainInIsStagedAs is implemented by GitAPI.GoToolchainInIsStagedAs.
	SentenceGoToolchainInIsStagedAs Sentence = `^the go toolchain in ` + quoted + ` is staged as ` + quoted + `$`

	// SentenceCommitIsPushed is implemented by GitAPI.CommitIsPushed.
	SentenceCommitIsPushed Sentence = `^a commit is pushed` + within + withParameters + `$`
	// SentenceMergeRequestIsOpenedInto is implemented by GitAPI.MergeRequestIsOpenedInto.
	SentenceMergeRequestIsOpenedInto Sentence = `^a merge request is opened into ` + quoted + within + withParameters + `$`
)

// The sentences of WorkflowAPI.
const (
	// SentenceProject is implemented by WorkflowAPI.Project.
	SentenceProject Sentence = `^the project ` + quoted + ` on ` + quoted + `$`
	// SentenceUsingWorkflow is implemented by WorkflowAPI.UsingWorkflow.
	SentenceUsingWorkflow Sentence = `^using workflow ` + quoted + `$`

	// SentenceWorkflowIsStarted is implemented by WorkflowAPI.WorkflowIsStarted.
	SentenceWorkflowIsStarted Sentence = `^the workflow is started` + within + withParameters + `$`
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
