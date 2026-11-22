package workflow

import (
	"context"
	"time"

	"github.com/cucumber/godog"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

type EngineFactory func(plugin.EngineState) (Engine, error)

// Engine runs workflows: it starts one when the scenario says so, and checks the
// workflow, its jobs, their logs and artifacts. It reads the branch, commit and merge
// request the repository worked on from the scenario's State. Every engine implements
// it; one that is not the repository's CI, such as Argo Workflows, implements only it.
//
// The actions that can pass variables to the workflow or the job have a second method,
// <Action>WithVariables, for the sentence with the `with the variables:` table.
type Engine interface {
	// UsingWorkflow implements `And using workflow {{.workflow}}`: a glob matched against
	// the workflow's name.
	UsingWorkflow(ctx context.Context, workflow string) (context.Context, error)

	// WorkflowIsStartedOnBranch implements `When the workflow is started on the branch`:
	// the workflow runs on the branch the scenario works on.
	WorkflowIsStartedOnBranch(ctx context.Context) (context.Context, error)
	// WorkflowIsStartedOnBranchWithVariables implements `When the workflow is started on
	// the branch with the variables:`: the same, with the variables of its table.
	WorkflowIsStartedOnBranchWithVariables(ctx context.Context, variables *godog.Table) (context.Context, error)
	// WorkflowIsStartedOnCommit implements `When the workflow is started on the commit`:
	// the workflow runs on the commit the scenario made.
	WorkflowIsStartedOnCommit(ctx context.Context) (context.Context, error)
	// WorkflowIsStartedOnCommitWithVariables implements `When the workflow is started on
	// the commit with the variables:`: the same, with the variables of its table.
	WorkflowIsStartedOnCommitWithVariables(ctx context.Context, variables *godog.Table) (context.Context, error)
	// UserTriggersJob implements `When a user triggers job {{.job}}`: a person starts a
	// manual job that is waiting for them; the automation never starts it on its own.
	// It waits until the job exists and is StatusWaiting, until ctx is done, and fails at
	// once if the job reaches a final status first.
	UserTriggersJob(ctx context.Context, job string) (context.Context, error)
	// UserTriggersJobWithVariables implements `When a user triggers job {{.job}} with the
	// variables:`: the same, with the variables of its table.
	UserTriggersJobWithVariables(ctx context.Context, job string, variables *godog.Table) (context.Context, error)
	// WorkflowStatusShouldBe implements `Then the workflow status should be {{.status}}`.
	WorkflowStatusShouldBe(ctx context.Context, status string) error
	// WorkflowShouldTakeAtMost implements `Then the workflow should take at most {{.duration}}`.
	WorkflowShouldTakeAtMost(ctx context.Context, limit time.Duration) error
	// WorkflowShouldTakeAtLeast implements `Then the workflow should take at least {{.duration}}`.
	WorkflowShouldTakeAtLeast(ctx context.Context, limit time.Duration) error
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
	JobShouldTakeAtMost(ctx context.Context, job string, limit time.Duration) error
	// JobShouldTakeAtLeast implements `Then job {{.job}} should take at least {{.duration}}`.
	JobShouldTakeAtLeast(ctx context.Context, job string, limit time.Duration) error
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
	Not() NegatedEngine
}

// NegatedEngine holds every expectation of Engine that has a negated form, with the
// same signature as its positive form.
type NegatedEngine interface {
	// JobShouldExist implements `Then no job {{.job}} should exist`.
	JobShouldExist(ctx context.Context, job string) error
	// JobLogShouldContain implements `Then job {{.job}} log should not contain {{.text}}`.
	JobLogShouldContain(ctx context.Context, job, text string) error
	// JobLogShouldMatch implements `Then job {{.job}} log should not match {{.regex}}`.
	JobLogShouldMatch(ctx context.Context, job, regex string) error
}

type GitEngine interface {
	Engine

	// WorkflowIsStartedOnMergeRequest implements `When the workflow is started on the
	// merge request`: a merge request workflow for the merge request of the scenario.
	WorkflowIsStartedOnMergeRequest(ctx context.Context) (context.Context, error)
	// WorkflowShouldBeTriggered implements `Then a workflow should be triggered`: a
	// workflow the engine started on the last Git event.
	WorkflowShouldBeTriggered(ctx context.Context) error

	// NotGit returns the negated form of the expectations a GitEngine adds. Not keeps
	// returning those of Engine, since Go does not let GitEngine narrow its result.
	NotGit() NegatedGitEngine
}

// NegatedGitEngine holds every expectation of GitEngine that has a negated form.
type NegatedGitEngine interface {
	NegatedEngine

	// WorkflowShouldBeTriggered implements `Then no workflow should be triggered`.
	WorkflowShouldBeTriggered(ctx context.Context) error
}
