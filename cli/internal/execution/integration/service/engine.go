package service

import (
	"context"
	"regexp"
	"time"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

// variables is nil when the sentence has no `with the variables {table}`.
type Engine interface {
	UsingWorkflow(ctx context.Context, workflow step.Glob) (context.Context, error)

	WorkflowIsStartedOnBranch(ctx context.Context, variables []Variable) (context.Context, error)
	WorkflowIsStartedOnCommit(ctx context.Context, variables []Variable) (context.Context, error)
	// It blocks until the job is WAITING, bounded by ctx, and fails at once if the job
	// reaches a final status first.
	UserTriggersJob(ctx context.Context, job string, variables []Variable) (context.Context, error)
	WorkflowStatusShouldBe(ctx context.Context, status Status) error
	WorkflowShouldTakeAtMost(ctx context.Context, limit time.Duration) error
	WorkflowShouldTakeAtLeast(ctx context.Context, limit time.Duration) error
	WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts []string) error

	JobsShouldBe(ctx context.Context, jobs []JobRow) error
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

	// On the last Git event.
	WorkflowShouldBeTriggered(ctx context.Context) error
	// No workflow appears on the last Git event before ctx is done.
	NoWorkflowShouldBeTriggered(ctx context.Context) error
}

// GitHub's own CI has none: a pull request run starts only on a pull request event.
type MergeRequestStarter interface {
	WorkflowIsStartedOnMergeRequest(ctx context.Context) (context.Context, error)
}
