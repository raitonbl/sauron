package gitlab

import (
	"context"
	"errors"

	"github.com/cucumber/godog"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// ErrNotImplemented is returned by every sentence until the GitLab adapter is written.
var ErrNotImplemented = errors.New("gitlab: not implemented")

// GitlabAPI drives GitLab: it implements workflow.GitAPI and workflow.WorkflowAPI, and
// its negated form (Not) implements workflow.NegatedWorkflowAPI.
//
// Every sentence is a stub that returns ErrNotImplemented; a sentence that returns a
// context returns the one it was given, since godog refuses a nil one.
type GitlabAPI struct {
	isDenyStatementDefined bool
	state                  *State
	client                 *gl.Client
}

// New returns a GitlabAPI that reaches GitLab through client, with an empty State.
// A scenario gets a new value, so scenarios never share state.
func New(client *gl.Client) *GitlabAPI {
	return &GitlabAPI{client: client, state: &State{}}
}

// Not returns the negated form of the expectations that have one: a GitlabAPI with the
// negated flag set, sharing the client and the state, so a negated expectation reads
// the same workflow as the positive ones. A value that is already negated is returned
// as it is.
func (a *GitlabAPI) Not() workflow.NegatedWorkflowAPI {
	if a.isDenyStatementDefined {
		return a
	}
	return &GitlabAPI{client: a.client, state: a.state, isDenyStatementDefined: true}
}

// MergeRequestIsOpen is a stub.
func (*GitlabAPI) MergeRequestIsOpen(ctx context.Context, _ int) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// FileIsStagedWith is a stub.
func (*GitlabAPI) FileIsStagedWith(ctx context.Context, _ string, _ *godog.DocString) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// NpmPackageVersionIsStagedAs is a stub.
func (*GitlabAPI) NpmPackageVersionIsStagedAs(ctx context.Context, _ string) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// NpmPackageVersionInIsStagedAs is a stub.
func (*GitlabAPI) NpmPackageVersionInIsStagedAs(ctx context.Context, _, _ string) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// MavenProjectVersionIsStagedAs is a stub.
func (*GitlabAPI) MavenProjectVersionIsStagedAs(ctx context.Context, _ string) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// MavenProjectVersionInIsStagedAs is a stub.
func (*GitlabAPI) MavenProjectVersionInIsStagedAs(ctx context.Context, _, _ string) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// MergeRequestIsOpenedFromBranch is a stub.
func (*GitlabAPI) MergeRequestIsOpenedFromBranch(ctx context.Context, _, _ string, _ *godog.Table) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// MergeRequestIsOpenedFromNewBranch is a stub.
func (*GitlabAPI) MergeRequestIsOpenedFromNewBranch(ctx context.Context, _, _, _ string, _ *godog.Table) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// MergeRequestIsOpenedFromNewBranchMatching is a stub.
func (*GitlabAPI) MergeRequestIsOpenedFromNewBranchMatching(ctx context.Context, _, _, _ string, _ *godog.Table) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// CommitIsPushedToBranch is a stub.
func (*GitlabAPI) CommitIsPushedToBranch(ctx context.Context, _ string, _ *godog.Table) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// CommitIsPushedToNewBranch is a stub.
func (*GitlabAPI) CommitIsPushedToNewBranch(ctx context.Context, _, _ string, _ *godog.Table) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// CommitIsPushedToNewBranchMatching is a stub.
func (*GitlabAPI) CommitIsPushedToNewBranchMatching(ctx context.Context, _, _ string, _ *godog.Table) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// CommitIsPushedToMergeRequest is a stub.
func (*GitlabAPI) CommitIsPushedToMergeRequest(ctx context.Context, _ *godog.Table) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// Project is a stub.
func (*GitlabAPI) Project(ctx context.Context, _, _ string) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// UsingWorkflow is a stub.
func (*GitlabAPI) UsingWorkflow(ctx context.Context, _ string) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// WorkflowIsSubmitted is a stub.
func (*GitlabAPI) WorkflowIsSubmitted(ctx context.Context, _ *godog.Table) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// UserTriggersJob is a stub.
func (*GitlabAPI) UserTriggersJob(ctx context.Context, _ string, _ *godog.Table) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// NewWorkflowIsRequestedForMergeRequest is a stub.
func (*GitlabAPI) NewWorkflowIsRequestedForMergeRequest(ctx context.Context, _ *godog.Table) (context.Context, error) {
	return ctx, ErrNotImplemented
}

// WorkflowShouldBeTriggered is a stub.
func (*GitlabAPI) WorkflowShouldBeTriggered(context.Context) error {
	return ErrNotImplemented
}

// WorkflowStatusShouldBe is a stub.
func (*GitlabAPI) WorkflowStatusShouldBe(context.Context, string) error {
	return ErrNotImplemented
}

// WorkflowShouldTakeAtMost is a stub.
func (*GitlabAPI) WorkflowShouldTakeAtMost(context.Context, string) error {
	return ErrNotImplemented
}

// WorkflowShouldTakeAtLeast is a stub.
func (*GitlabAPI) WorkflowShouldTakeAtLeast(context.Context, string) error {
	return ErrNotImplemented
}

// WorkflowShouldHaveAnArtifact is a stub.
func (*GitlabAPI) WorkflowShouldHaveAnArtifact(context.Context, string) error {
	return ErrNotImplemented
}

// WorkflowShouldHaveTheArtifacts is a stub.
func (*GitlabAPI) WorkflowShouldHaveTheArtifacts(context.Context, *godog.Table) error {
	return ErrNotImplemented
}

// JobsShouldBe is a stub.
func (*GitlabAPI) JobsShouldBe(context.Context, *godog.Table) error {
	return ErrNotImplemented
}

// JobsShouldBeExactly is a stub.
func (*GitlabAPI) JobsShouldBeExactly(context.Context, *godog.Table) error {
	return ErrNotImplemented
}

// JobShouldExist is a stub.
func (*GitlabAPI) JobShouldExist(context.Context, string) error {
	return ErrNotImplemented
}

// JobStatusShouldBe is a stub.
func (*GitlabAPI) JobStatusShouldBe(context.Context, string, string) error {
	return ErrNotImplemented
}

// JobShouldTakeAtMost is a stub.
func (*GitlabAPI) JobShouldTakeAtMost(context.Context, string, string) error {
	return ErrNotImplemented
}

// JobShouldTakeAtLeast is a stub.
func (*GitlabAPI) JobShouldTakeAtLeast(context.Context, string, string) error {
	return ErrNotImplemented
}

// JobLogShouldContain is a stub.
func (*GitlabAPI) JobLogShouldContain(context.Context, string, string) error {
	return ErrNotImplemented
}

// JobLogShouldMatch is a stub.
func (*GitlabAPI) JobLogShouldMatch(context.Context, string, string) error {
	return ErrNotImplemented
}

// JobShouldHaveAnArtifact is a stub.
func (*GitlabAPI) JobShouldHaveAnArtifact(context.Context, string, string) error {
	return ErrNotImplemented
}

// JobShouldHaveTheArtifacts is a stub.
func (*GitlabAPI) JobShouldHaveTheArtifacts(context.Context, string, *godog.Table) error {
	return ErrNotImplemented
}
