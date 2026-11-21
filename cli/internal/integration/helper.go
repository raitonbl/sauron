package integration

import (
	"context"
	"errors"
	"fmt"

	"github.com/cucumber/godog"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
)

type stepRegistry interface {
	Step(expr, stepFunc any)
}

// newInitializer binds every scenario to a repository and an engine of its own, which
// share the scenario's state, and to the plugins' expressions. A scenario that cannot
// be bound fails with the cause, before its first step.
func newInitializer(
	logger *zap.Logger,
	registry plugin.Registry,
	engines workflow.EngineFactory,
	repositories workflow.RepositoryFactory,
) Initializer {
	return func(sc *godog.ScenarioContext) {
		state := workflow.NewState()
		var problems []error
		if r, err := repositories.New(state); err != nil {
			problems = append(problems, fmt.Errorf("integration: repository: %w", err))
		} else {
			bindToRepository(sc, r)
		}
		if e, err := engines.New(state); err != nil {
			problems = append(problems, fmt.Errorf("integration: engine: %w", err))
		} else {
			bindToEngine(sc, e)
		}
		if err := registry.BindTo(sc); err != nil {
			problems = append(problems, fmt.Errorf("integration: plugins: %w", err))
		}
		if err := errors.Join(problems...); err != nil {
			logger.Error("the scenario could not be bound", zap.Error(err))
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) { return ctx, err })
		}
	}
}

func bindToRepository(sc stepRegistry, r workflow.Repository) {
	sc.Step(string(SentenceProject), r.Project)
	sc.Step(string(SentenceMergeRequestIsOpen), r.MergeRequestIsOpen)
	sc.Step(string(SentenceBranch), r.Branch)
	sc.Step(string(SentenceNewBranch), r.NewBranch)
	sc.Step(string(SentenceNewBranchMatching), r.NewBranchMatching)
	sc.Step(string(SentenceFileIsStagedWith), r.FileIsStagedWith)
	sc.Step(string(SentenceNpmPackageVersionIsStagedAs), r.NpmPackageVersionIsStagedAs)
	sc.Step(string(SentenceNpmPackageVersionInIsStagedAs), r.NpmPackageVersionInIsStagedAs)
	sc.Step(string(SentenceMavenProjectVersionIsStagedAs), r.MavenProjectVersionIsStagedAs)
	sc.Step(string(SentenceMavenProjectVersionInIsStagedAs), r.MavenProjectVersionInIsStagedAs)
	sc.Step(string(SentenceGoVersionIsStagedAs), r.GoVersionIsStagedAs)
	sc.Step(string(SentenceGoVersionInIsStagedAs), r.GoVersionInIsStagedAs)
	sc.Step(string(SentenceGoToolchainIsStagedAs), r.GoToolchainIsStagedAs)
	sc.Step(string(SentenceGoToolchainInIsStagedAs), r.GoToolchainInIsStagedAs)
	sc.Step(string(SentenceCommitIsPushed), func(ctx context.Context) (context.Context, error) {
		return r.CommitIsPushed(ctx, nil)
	})
	sc.Step(string(SentenceCommitIsPushedWithParameters), r.CommitIsPushed)
	sc.Step(string(SentenceMergeRequestIsOpenedInto), func(ctx context.Context, into string) (context.Context, error) {
		return r.MergeRequestIsOpenedInto(ctx, into, nil)
	})
	sc.Step(string(SentenceMergeRequestIsOpenedIntoWithParameters), r.MergeRequestIsOpenedInto)
}

func bindToEngine(sc stepRegistry, e workflow.Engine) {
	sc.Step(string(SentenceUsingWorkflow), e.UsingWorkflow)
	sc.Step(string(SentenceWorkflowIsStartedOnBranch), func(ctx context.Context) (context.Context, error) {
		return e.WorkflowIsStartedOnBranch(ctx, nil)
	})
	sc.Step(string(SentenceWorkflowIsStartedOnBranchWithParameters), e.WorkflowIsStartedOnBranch)
	sc.Step(string(SentenceWorkflowIsStartedOnCommit), func(ctx context.Context) (context.Context, error) {
		return e.WorkflowIsStartedOnCommit(ctx, nil)
	})
	sc.Step(string(SentenceWorkflowIsStartedOnCommitWithParameters), e.WorkflowIsStartedOnCommit)
	sc.Step(string(SentenceUserTriggersJob), func(ctx context.Context, job string) (context.Context, error) {
		return e.UserTriggersJob(ctx, job, nil)
	})
	sc.Step(string(SentenceUserTriggersJobWithParameters), e.UserTriggersJob)
	sc.Step(string(SentenceWorkflowStatusShouldBe), e.WorkflowStatusShouldBe)
	sc.Step(string(SentenceWorkflowShouldTakeAtMost), e.WorkflowShouldTakeAtMost)
	sc.Step(string(SentenceWorkflowShouldTakeAtLeast), e.WorkflowShouldTakeAtLeast)
	sc.Step(string(SentenceWorkflowShouldHaveAnArtifact), e.WorkflowShouldHaveAnArtifact)
	sc.Step(string(SentenceWorkflowShouldHaveTheArtifacts), e.WorkflowShouldHaveTheArtifacts)
	sc.Step(string(SentenceJobsShouldBe), e.JobsShouldBe)
	sc.Step(string(SentenceJobsShouldBeExactly), e.JobsShouldBeExactly)
	sc.Step(string(SentenceJobShouldExist), e.JobShouldExist)
	sc.Step(string(SentenceJobStatusShouldBe), e.JobStatusShouldBe)
	sc.Step(string(SentenceJobShouldTakeAtMost), e.JobShouldTakeAtMost)
	sc.Step(string(SentenceJobShouldTakeAtLeast), e.JobShouldTakeAtLeast)
	sc.Step(string(SentenceJobLogShouldContain), e.JobLogShouldContain)
	sc.Step(string(SentenceJobLogShouldMatch), e.JobLogShouldMatch)
	sc.Step(string(SentenceJobShouldHaveAnArtifact), e.JobShouldHaveAnArtifact)
	sc.Step(string(SentenceJobShouldHaveTheArtifacts), e.JobShouldHaveTheArtifacts)
	not := e.Not()
	sc.Step(string(SentenceNoJobShouldExist), not.JobShouldExist)
	sc.Step(string(SentenceJobLogShouldNotContain), not.JobLogShouldContain)
	sc.Step(string(SentenceJobLogShouldNotMatch), not.JobLogShouldMatch)
	g, ok := e.(workflow.GitEngine)
	if !ok {
		return
	}
	sc.Step(string(SentenceWorkflowIsStartedOnMergeRequest), func(ctx context.Context) (context.Context, error) {
		return g.WorkflowIsStartedOnMergeRequest(ctx, nil)
	})
	sc.Step(string(SentenceWorkflowIsStartedOnMergeRequestWithParameters), g.WorkflowIsStartedOnMergeRequest)
	sc.Step(string(SentenceWorkflowShouldBeTriggered), g.WorkflowShouldBeTriggered)
	sc.Step(string(SentenceNoWorkflowShouldBeTriggered), g.NotGit().WorkflowShouldBeTriggered)
}
