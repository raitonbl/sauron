package service

import (
	"context"
	"regexp"
	"time"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// Engine runs workflows: it starts one when the scenario says so, and checks the
// workflow, its jobs, their logs and artifacts. It reads the branch, commit and merge
// request the repository worked on from the scenario's State. Every engine implements
// it; one that is not the repository's CI, such as Argo Workflows, implements only it.
//
// The binder reads each table and status before a method runs. An action that can pass
// variables to the workflow or the job takes the rows of its `with the variables {table}`;
// nil when the sentence has none.
type Engine interface {
	UsingWorkflow(ctx context.Context, workflow step.Glob) (context.Context, error)

	WorkflowIsStartedOnBranch(ctx context.Context, variables []Variable) (context.Context, error)
	WorkflowIsStartedOnCommit(ctx context.Context, variables []Variable) (context.Context, error)
	// A person starts a manual job that is waiting for them; the automation never starts it
	// on its own. It waits until the job exists and is StatusWaiting, until ctx is done, and
	// fails at once if the job reaches a final status first.
	UserTriggersJob(ctx context.Context, job string, variables []Variable) (context.Context, error)
	WorkflowStatusShouldBe(ctx context.Context, status Status) error
	WorkflowShouldTakeAtMost(ctx context.Context, limit time.Duration) error
	WorkflowShouldTakeAtLeast(ctx context.Context, limit time.Duration) error
	WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts []string) error

	// Every listed job exists and matches; other jobs may exist.
	JobsShouldBe(ctx context.Context, jobs []JobRow) error
	// No other jobs may exist.
	JobsShouldBeExactly(ctx context.Context, jobs []JobRow) error

	JobShouldExist(ctx context.Context, job string) error
	NoJobShouldExist(ctx context.Context, job string) error
	JobStatusShouldBe(ctx context.Context, job string, status Status) error
	JobShouldTakeAtMost(ctx context.Context, job string, limit time.Duration) error
	JobShouldTakeAtLeast(ctx context.Context, job string, limit time.Duration) error
	JobLogShouldContain(ctx context.Context, job, text string) error
	JobLogShouldNotContain(ctx context.Context, job, text string) error
	JobLogShouldMatch(ctx context.Context, job string, re *regexp.Regexp) error
	JobLogShouldNotMatch(ctx context.Context, job string, re *regexp.Regexp) error
	JobShouldHaveTheArtifacts(ctx context.Context, job string, artifacts []string) error
}

type GitEngine interface {
	Engine

	// A workflow the engine started on the last Git event.
	WorkflowShouldBeTriggered(ctx context.Context) error
	// No workflow appears on the last Git event before ctx is done.
	NoWorkflowShouldBeTriggered(ctx context.Context) error
}

// GitHub's own CI has none: a pull request run starts only on a pull request event.
type MergeRequestStarter interface {
	WorkflowIsStartedOnMergeRequest(ctx context.Context) (context.Context, error)
}
