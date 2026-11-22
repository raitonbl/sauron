package provider

import (
	"context"
	"regexp"
	"time"

	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// Engine runs workflows: it starts one when the scenario says so, and checks the
// workflow, its jobs, their logs and artifacts. It reads the branch, commit and merge
// request the repository worked on from the scenario's State. Every engine implements
// it; one that is not the repository's CI, such as Argo Workflows, implements only it.
//
// The binder reads each table and status before a method runs. An action that can pass
// variables to the workflow or the job takes the rows of its `with the variables:`
// table; nil when the sentence has none.
type Engine interface {
	// UsingWorkflow implements `And using workflow {{.workflow}}`: a glob matched against
	// the workflow's name.
	UsingWorkflow(ctx context.Context, workflow step.Glob) (context.Context, error)

	// WorkflowIsStartedOnBranch implements `When the workflow is started on the branch`
	// [with the variables:]: the workflow runs on the branch the scenario works on.
	WorkflowIsStartedOnBranch(ctx context.Context, variables []Variable) (context.Context, error)
	// WorkflowIsStartedOnCommit implements `When the workflow is started on the commit`
	// [with the variables:]: the workflow runs on the commit the scenario made.
	WorkflowIsStartedOnCommit(ctx context.Context, variables []Variable) (context.Context, error)
	// UserTriggersJob implements `When a user triggers job {{.job}}` [with the
	// variables:]: a person starts a manual job that is waiting for them; the automation
	// never starts it on its own. It waits until the job exists and is StatusWaiting,
	// until ctx is done, and fails at once if the job reaches a final status first.
	UserTriggersJob(ctx context.Context, job string, variables []Variable) (context.Context, error)
	// WorkflowStatusShouldBe implements `Then the workflow status should be {{.status}}`.
	WorkflowStatusShouldBe(ctx context.Context, status Status) error
	// WorkflowShouldTakeAtMost implements `Then the workflow should take at most {{.duration}}`.
	WorkflowShouldTakeAtMost(ctx context.Context, limit time.Duration) error
	// WorkflowShouldTakeAtLeast implements `Then the workflow should take at least {{.duration}}`.
	WorkflowShouldTakeAtLeast(ctx context.Context, limit time.Duration) error
	// WorkflowShouldHaveAnArtifact implements `Then the workflow should have an artifact {{.artifact}}`.
	WorkflowShouldHaveAnArtifact(ctx context.Context, artifact string) error
	// WorkflowShouldHaveTheArtifacts implements `Then the workflow should have the artifacts:` and its table.
	WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts []string) error

	// JobsShouldBe implements `Then the jobs should be:`: every listed job exists and
	// matches; other jobs may exist.
	JobsShouldBe(ctx context.Context, jobs []JobRow) error
	// JobsShouldBeExactly implements `Then the jobs should be exactly:`: no other jobs may exist.
	JobsShouldBeExactly(ctx context.Context, jobs []JobRow) error

	// JobShouldExist implements `Then job {{.job}} should exist`.
	JobShouldExist(ctx context.Context, job string) error
	// NoJobShouldExist implements `Then no job {{.job}} should exist`.
	NoJobShouldExist(ctx context.Context, job string) error
	// JobStatusShouldBe implements `Then job {{.job}} status should be {{.status}}`.
	JobStatusShouldBe(ctx context.Context, job string, status Status) error
	// JobShouldTakeAtMost implements `Then job {{.job}} should take at most {{.duration}}`.
	JobShouldTakeAtMost(ctx context.Context, job string, limit time.Duration) error
	// JobShouldTakeAtLeast implements `Then job {{.job}} should take at least {{.duration}}`.
	JobShouldTakeAtLeast(ctx context.Context, job string, limit time.Duration) error
	// JobLogShouldContain implements `Then job {{.job}} log should contain {{.text}}`.
	JobLogShouldContain(ctx context.Context, job, text string) error
	// JobLogShouldNotContain implements `Then job {{.job}} log should not contain {{.text}}`.
	JobLogShouldNotContain(ctx context.Context, job, text string) error
	// JobLogShouldMatch implements `Then job {{.job}} log should match {{.regex}}`.
	JobLogShouldMatch(ctx context.Context, job string, re *regexp.Regexp) error
	// JobLogShouldNotMatch implements `Then job {{.job}} log should not match {{.regex}}`.
	JobLogShouldNotMatch(ctx context.Context, job string, re *regexp.Regexp) error
	// JobShouldHaveAnArtifact implements `Then job {{.job}} should have an artifact {{.artifact}}`.
	JobShouldHaveAnArtifact(ctx context.Context, job, artifact string) error
	// JobShouldHaveTheArtifacts implements `Then job {{.job}} should have the artifacts:` and its table.
	JobShouldHaveTheArtifacts(ctx context.Context, job string, artifacts []string) error
}

type GitEngine interface {
	Engine

	// WorkflowIsStartedOnMergeRequest implements `When the workflow is started on the
	// merge request`: a merge request workflow for the merge request of the scenario.
	WorkflowIsStartedOnMergeRequest(ctx context.Context) (context.Context, error)
	// WorkflowShouldBeTriggered implements `Then a workflow should be triggered`: a
	// workflow the engine started on the last Git event.
	WorkflowShouldBeTriggered(ctx context.Context) error
	// NoWorkflowShouldBeTriggered implements `Then no workflow should be triggered`:
	// no workflow appears on the last Git event before ctx is done.
	NoWorkflowShouldBeTriggered(ctx context.Context) error
}
