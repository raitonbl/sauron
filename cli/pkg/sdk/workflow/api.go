package workflow

import (
	"context"

	"github.com/cucumber/godog"
)

// GitAPI holds the sentences that act on the Git side of a project: its merge requests,
// its staged changes and the Git events (pushes, merge requests) that trigger a workflow.
// Only a service driven by Git events implements it.
type GitAPI interface {

	// MergeRequestIsOpen implements `And the merge request {{.id}} is open`.
	MergeRequestIsOpen(ctx context.Context, id int) (context.Context, error)

	// FileIsStagedWith implements `Given the file {{.path}} is staged with:` and its doc string.
	FileIsStagedWith(ctx context.Context, path string, content *godog.DocString) (context.Context, error)
	// NpmPackageVersionIsStagedAs implements `Given the npm package version is staged as {{.version}}`.
	NpmPackageVersionIsStagedAs(ctx context.Context, version string) (context.Context, error)
	// NpmPackageVersionInIsStagedAs implements
	// `Given the npm package version in {{.path}} is staged as {{.version}}`.
	NpmPackageVersionInIsStagedAs(ctx context.Context, path, version string) (context.Context, error)
	// MavenProjectVersionIsStagedAs implements `Given the maven project version is staged as {{.version}}`.
	MavenProjectVersionIsStagedAs(ctx context.Context, version string) (context.Context, error)
	// MavenProjectVersionInIsStagedAs implements
	// `Given the maven project version in {{.path}} is staged as {{.version}}`.
	MavenProjectVersionInIsStagedAs(ctx context.Context, path, version string) (context.Context, error)

	// MergeRequestIsOpenedFromBranch implements
	// `When a merge request is opened from {{.branch}} into {{.target}}`.
	MergeRequestIsOpenedFromBranch(ctx context.Context, branch, into string, params *godog.Table) (context.Context, error)
	// MergeRequestIsOpenedFromNewBranch implements
	// `When a merge request is opened from a new branch {{.name}} based on {{.base}} into {{.target}}`.
	MergeRequestIsOpenedFromNewBranch(ctx context.Context, name, base, into string, params *godog.Table) (context.Context, error)
	// MergeRequestIsOpenedFromNewBranchMatching implements
	// `When a merge request is opened from a new branch matching {{.pattern}} based on {{.base}} into {{.target}}`.
	MergeRequestIsOpenedFromNewBranchMatching(ctx context.Context, pattern, base, into string, params *godog.Table) (context.Context, error)
	// CommitIsPushedToBranch implements `When a commit is pushed to {{.branch}}`.
	CommitIsPushedToBranch(ctx context.Context, branch string, params *godog.Table) (context.Context, error)
	// CommitIsPushedToNewBranch implements
	// `When a commit is pushed to a new branch {{.name}} based on {{.base}}`.
	CommitIsPushedToNewBranch(ctx context.Context, name, base string, params *godog.Table) (context.Context, error)
	// CommitIsPushedToNewBranchMatching implements
	// `When a commit is pushed to a new branch matching {{.pattern}} based on {{.base}}`.
	CommitIsPushedToNewBranchMatching(ctx context.Context, pattern, base string, params *godog.Table) (context.Context, error)
	// CommitIsPushedToMergeRequest implements `When a commit is pushed to the merge request`.
	CommitIsPushedToMergeRequest(ctx context.Context, params *godog.Table) (context.Context, error)
}

// WorkflowAPI holds the sentences that interact with the workflow (pipeline) itself: the
// project and workflow it targets, starting a workflow or a job directly, and every
// expectation on the workflow, its jobs, their logs and artifacts. Every service
// implements it.
type WorkflowAPI interface {
	// Project implements `Given the project {{.project}} on service {{.service}}`.
	Project(ctx context.Context, project, service string) (context.Context, error)
	// UsingWorkflow implements `And using workflow {{.workflow}}`.
	UsingWorkflow(ctx context.Context, workflow string) (context.Context, error)

	// Every action takes the optional `with parameters:` table as params; it is nil when
	// the sentence has none.

	// WorkflowIsSubmitted implements `When the workflow is submitted`.
	WorkflowIsSubmitted(ctx context.Context, params *godog.Table) (context.Context, error)
	// UserTriggersJob implements `When a user triggers job {{.job}}`: a person starts a
	// manual job that is waiting for them; the automation never starts it on its own.
	// It waits until the job exists and is StatusWaiting, until ctx is done, and fails at
	// once if the job reaches a final status first. The `once available within
	// {{.duration}}` form only changes that deadline.
	UserTriggersJob(ctx context.Context, job string, params *godog.Table) (context.Context, error)
	// NewWorkflowIsRequestedForMergeRequest implements
	// `When a new workflow is requested for the merge request`. A service that cannot
	// start a workflow for a merge request fails the sentence with an error saying so.
	NewWorkflowIsRequestedForMergeRequest(ctx context.Context, params *godog.Table) (context.Context, error)

	// WorkflowShouldBeTriggered implements `Then a workflow should be triggered`.
	WorkflowShouldBeTriggered(ctx context.Context) error
	// WorkflowStatusShouldBe implements `Then the workflow status should be {{.status}}`.
	WorkflowStatusShouldBe(ctx context.Context, status string) error
	// WorkflowShouldTakeAtMost implements `Then the workflow should take at most {{.duration}}`.
	WorkflowShouldTakeAtMost(ctx context.Context, duration string) error
	// WorkflowShouldTakeAtLeast implements `Then the workflow should take at least {{.duration}}`.
	WorkflowShouldTakeAtLeast(ctx context.Context, duration string) error
	// WorkflowShouldHaveAnArtifact implements `Then the workflow should have an artifact {{.artifact}}`.
	WorkflowShouldHaveAnArtifact(ctx context.Context, artifact string) error
	// WorkflowShouldHaveTheArtifacts implements `Then the workflow should have the artifacts:` and its table.
	WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts *godog.Table) error

	// JobsShouldBe implements `Then the jobs should be:`: every listed job exists and
	// matches; other jobs may exist.
	JobsShouldBe(ctx context.Context, jobs *godog.Table) error
	// JobsShouldBeExactly implements `Then the jobs should be exactly:`: no other jobs may exist.
	JobsShouldBeExactly(ctx context.Context, jobs *godog.Table) error

	// JobShouldExist implements `Then job {{.job}} should exist`.
	JobShouldExist(ctx context.Context, job string) error
	// JobStatusShouldBe implements `Then job {{.job}} status should be {{.status}}`.
	JobStatusShouldBe(ctx context.Context, job, status string) error
	// JobShouldTakeAtMost implements `Then job {{.job}} should take at most {{.duration}}`.
	JobShouldTakeAtMost(ctx context.Context, job, duration string) error
	// JobShouldTakeAtLeast implements `Then job {{.job}} should take at least {{.duration}}`.
	JobShouldTakeAtLeast(ctx context.Context, job, duration string) error
	// JobLogShouldContain implements `Then job {{.job}} log should contain {{.text}}`.
	JobLogShouldContain(ctx context.Context, job, text string) error
	// JobLogShouldMatch implements `Then job {{.job}} log should match {{.regex}}`.
	JobLogShouldMatch(ctx context.Context, job, regex string) error
	// JobShouldHaveAnArtifact implements `Then job {{.job}} should have an artifact {{.artifact}}`.
	JobShouldHaveAnArtifact(ctx context.Context, job, artifact string) error
	// JobShouldHaveTheArtifacts implements `Then job {{.job}} should have the artifacts:` and its table.
	JobShouldHaveTheArtifacts(ctx context.Context, job string, artifacts *godog.Table) error

	// Not returns the negated form of the expectations that have one. It shares this
	// scenario's state.
	Not() NegatedWorkflowAPI
}

// NegatedWorkflowAPI holds every expectation that has a negated form, with the same signature as
// its positive form in WorkflowAPI.
type NegatedWorkflowAPI interface {
	// WorkflowShouldBeTriggered implements `Then no workflow should be triggered`.
	WorkflowShouldBeTriggered(ctx context.Context) error
	// JobShouldExist implements `Then no job {{.job}} should exist`.
	JobShouldExist(ctx context.Context, job string) error
	// JobLogShouldContain implements `Then job {{.job}} log should not contain {{.text}}`.
	JobLogShouldContain(ctx context.Context, job, text string) error
	// JobLogShouldMatch implements `Then job {{.job}} log should not match {{.regex}}`.
	JobLogShouldMatch(ctx context.Context, job, regex string) error
}

type GitProvider interface {
	GitAPI
	WorkflowAPI
}
