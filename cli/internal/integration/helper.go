package integration

import (
	"context"
	"errors"
	"fmt"

	"github.com/cucumber/godog"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/integration/builtin"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
)

var (
	// ErrNotGitEngine fails a sentence only the repository's own CI carries out, when the
	// engine is another one.
	ErrNotGitEngine = errors.New("integration: the sentence needs the repository's CI as the engine: `$ref: repository`")
)

type stepRegistry interface {
	Step(expr, stepFunc any)
}

func newInitializer(logger *zap.Logger, registry plugin.Registry, driver builtin.DriverFactory) Initializer {
	return func(sc *godog.ScenarioContext) {
		var problems []error
		if d, err := driver(workflow.NewState()); err != nil {
			problems = append(problems, fmt.Errorf("integration: %w", err))
		} else {
			bindToEngine(sc, d)
			bindToRepository(sc, d)
		}
		registry.BindTo(sc)
		if err := errors.Join(problems...); err != nil {
			logger.Error("the scenario could not be bound", zap.Error(err))
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) { return ctx, err })
		}
	}
}

func bindToRepository(sc stepRegistry, r workflow.Repository) {
	sc.Step(SentenceProject.Bind(r.Project))
	sc.Step(SentenceMergeRequestIsOpen.Bind(r.MergeRequestIsOpen))
	sc.Step(SentenceBranch.Bind(r.Branch))
	sc.Step(SentenceNewBranch.Bind(r.NewBranch))
	sc.Step(SentenceNewBranchMatching.Bind(r.NewBranchMatching))
	sc.Step(SentenceFileIsStagedWith.Bind(r.FileIsStagedWith))
	sc.Step(SentenceNpmPackageVersionIsStagedAs.Bind(r.NpmPackageVersionIsStagedAs))
	sc.Step(SentenceNpmPackageVersionInIsStagedAs.Bind(r.NpmPackageVersionInIsStagedAs))
	sc.Step(SentenceMavenProjectVersionIsStagedAs.Bind(r.MavenProjectVersionIsStagedAs))
	sc.Step(SentenceMavenProjectVersionInIsStagedAs.Bind(r.MavenProjectVersionInIsStagedAs))
	sc.Step(SentenceGoVersionIsStagedAs.Bind(r.GoVersionIsStagedAs))
	sc.Step(SentenceGoVersionInIsStagedAs.Bind(r.GoVersionInIsStagedAs))
	sc.Step(SentenceGoToolchainIsStagedAs.Bind(r.GoToolchainIsStagedAs))
	sc.Step(SentenceGoToolchainInIsStagedAs.Bind(r.GoToolchainInIsStagedAs))
	sc.Step(SentenceCommitIsPushed.Bind(r.CommitIsPushed))
	sc.Step(SentenceMergeRequestIsOpenedInto.Bind(r.MergeRequestIsOpenedInto))
}

func bindToEngine(sc stepRegistry, e workflow.Engine) {
	sc.Step(SentenceUsingWorkflow.Bind(e.UsingWorkflow))
	sc.Step(SentenceWorkflowIsStartedOnBranch.Bind(e.WorkflowIsStartedOnBranch))
	sc.Step(SentenceWorkflowIsStartedOnBranchWithVariables.Bind(e.WorkflowIsStartedOnBranchWithVariables))
	sc.Step(SentenceWorkflowIsStartedOnCommit.Bind(e.WorkflowIsStartedOnCommit))
	sc.Step(SentenceWorkflowIsStartedOnCommitWithVariables.Bind(e.WorkflowIsStartedOnCommitWithVariables))
	sc.Step(SentenceUserTriggersJob.Bind(e.UserTriggersJob))
	sc.Step(SentenceUserTriggersJobWithVariables.Bind(e.UserTriggersJobWithVariables))
	sc.Step(SentenceWorkflowStatusShouldBe.Bind(e.WorkflowStatusShouldBe))
	sc.Step(SentenceWorkflowShouldTakeAtMost.Bind(e.WorkflowShouldTakeAtMost))
	sc.Step(SentenceWorkflowShouldTakeAtLeast.Bind(e.WorkflowShouldTakeAtLeast))
	sc.Step(SentenceWorkflowShouldHaveAnArtifact.Bind(e.WorkflowShouldHaveAnArtifact))
	sc.Step(SentenceWorkflowShouldHaveTheArtifacts.Bind(e.WorkflowShouldHaveTheArtifacts))
	sc.Step(SentenceJobsShouldBe.Bind(e.JobsShouldBe))
	sc.Step(SentenceJobsShouldBeExactly.Bind(e.JobsShouldBeExactly))
	sc.Step(SentenceJobShouldExist.Bind(e.JobShouldExist))
	sc.Step(SentenceJobStatusShouldBe.Bind(e.JobStatusShouldBe))
	sc.Step(SentenceJobShouldTakeAtMost.Bind(e.JobShouldTakeAtMost))
	sc.Step(SentenceJobShouldTakeAtLeast.Bind(e.JobShouldTakeAtLeast))
	sc.Step(SentenceJobLogShouldContain.Bind(e.JobLogShouldContain))
	sc.Step(SentenceJobLogShouldMatch.Bind(e.JobLogShouldMatch))
	sc.Step(SentenceJobShouldHaveAnArtifact.Bind(e.JobShouldHaveAnArtifact))
	sc.Step(SentenceJobShouldHaveTheArtifacts.Bind(e.JobShouldHaveTheArtifacts))

	not := e.Not()
	sc.Step(SentenceNoJobShouldExist.Bind(not.JobShouldExist))
	sc.Step(SentenceJobLogShouldNotContain.Bind(not.JobLogShouldContain))
	sc.Step(SentenceJobLogShouldNotMatch.Bind(not.JobLogShouldMatch))

	g, ok := e.(workflow.GitEngine)
	if !ok {
		sc.Step(SentenceWorkflowIsStartedOnMergeRequest.Bind(func(ctx context.Context) (context.Context, error) {
			return ctx, ErrNotGitEngine
		}))
		sc.Step(SentenceWorkflowShouldBeTriggered.Bind(notGitEngine))
		sc.Step(SentenceNoWorkflowShouldBeTriggered.Bind(notGitEngine))
		return
	}
	sc.Step(SentenceWorkflowIsStartedOnMergeRequest.Bind(g.WorkflowIsStartedOnMergeRequest))
	sc.Step(SentenceWorkflowShouldBeTriggered.Bind(g.WorkflowShouldBeTriggered))
	sc.Step(SentenceNoWorkflowShouldBeTriggered.Bind(g.NotGit().WorkflowShouldBeTriggered))
}

func notGitEngine(context.Context) error {
	return ErrNotGitEngine
}
