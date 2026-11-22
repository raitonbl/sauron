package integration

import (
	"context"
	"errors"
	"fmt"

	"github.com/cucumber/godog"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/integration/builtin"
	"github.com/delfimarime/hecate/cli/internal/integration/dynamic"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
	"github.com/delfimarime/hecate/cli/internal/integration/state"
	"github.com/delfimarime/hecate/cli/pkg/kit/notation"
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

func newInitializer(
	logger *zap.Logger, registry plugin.Registry,
	driver builtin.DriverFactory, rc state.RunContext,
) Initializer {
	return func(sc *godog.ScenarioContext) {
		var problems []error
		shared := state.New()
		b := notation.NewBinder(
			dynamic.Resolver(shared, rc),
			notation.WithStepScope(shared.Open, shared.Seal),
		)
		if d, err := driver(shared); err != nil {
			problems = append(problems, fmt.Errorf("integration: %w", err))
		} else {
			bindToEngine(sc, binder{b}, d)
			bindToRepository(sc, binder{b}, d)
		}
		registry.BindTo(sc, b, shared)
		if err := errors.Join(problems...); err != nil {
			logger.Error("the scenario could not be bound", zap.Error(err))
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) { return ctx, err })
		}
	}
}

func bindToRepository(sc stepRegistry, b binder, r workflow.Repository) {
	sc.Step(b.Bind(SentenceProject, r.Project))
	sc.Step(b.Bind(SentenceMergeRequestIsOpen, r.MergeRequestIsOpen))
	sc.Step(b.Bind(SentenceBranch, r.Branch))
	sc.Step(b.Bind(SentenceNewBranch, r.NewBranch))
	sc.Step(b.Bind(SentenceNewBranchMatching, r.NewBranchMatching))
	sc.Step(b.Bind(SentenceFileIsStagedWith, r.FileIsStagedWith))
	sc.Step(b.Bind(SentenceNpmPackageVersionIsStagedAs, r.NpmPackageVersionIsStagedAs))
	sc.Step(b.Bind(SentenceNpmPackageVersionInIsStagedAs, r.NpmPackageVersionInIsStagedAs))
	sc.Step(b.Bind(SentenceMavenProjectVersionIsStagedAs, r.MavenProjectVersionIsStagedAs))
	sc.Step(b.Bind(SentenceMavenProjectVersionInIsStagedAs, r.MavenProjectVersionInIsStagedAs))
	sc.Step(b.Bind(SentenceGoVersionIsStagedAs, r.GoVersionIsStagedAs))
	sc.Step(b.Bind(SentenceGoVersionInIsStagedAs, r.GoVersionInIsStagedAs))
	sc.Step(b.Bind(SentenceGoToolchainIsStagedAs, r.GoToolchainIsStagedAs))
	sc.Step(b.Bind(SentenceGoToolchainInIsStagedAs, r.GoToolchainInIsStagedAs))
	sc.Step(b.Bind(SentenceCommitIsPushed, r.CommitIsPushed))
	sc.Step(b.Bind(SentenceMergeRequestIsOpenedInto, r.MergeRequestIsOpenedInto))
}

func bindToEngine(sc stepRegistry, b binder, e workflow.Engine) {
	sc.Step(b.Bind(SentenceUsingWorkflow, e.UsingWorkflow))
	sc.Step(b.Bind(SentenceWorkflowIsStartedOnBranch, e.WorkflowIsStartedOnBranch))
	sc.Step(b.Bind(SentenceWorkflowIsStartedOnBranchWithVariables, e.WorkflowIsStartedOnBranchWithVariables))
	sc.Step(b.Bind(SentenceWorkflowIsStartedOnCommit, e.WorkflowIsStartedOnCommit))
	sc.Step(b.Bind(SentenceWorkflowIsStartedOnCommitWithVariables, e.WorkflowIsStartedOnCommitWithVariables))
	sc.Step(b.Bind(SentenceUserTriggersJob, e.UserTriggersJob))
	sc.Step(b.Bind(SentenceUserTriggersJobWithVariables, e.UserTriggersJobWithVariables))
	sc.Step(b.Bind(SentenceWorkflowStatusShouldBe, e.WorkflowStatusShouldBe))
	sc.Step(b.Bind(SentenceWorkflowShouldTakeAtMost, e.WorkflowShouldTakeAtMost))
	sc.Step(b.Bind(SentenceWorkflowShouldTakeAtLeast, e.WorkflowShouldTakeAtLeast))
	sc.Step(b.Bind(SentenceWorkflowShouldHaveAnArtifact, e.WorkflowShouldHaveAnArtifact))
	sc.Step(b.Bind(SentenceWorkflowShouldHaveTheArtifacts, e.WorkflowShouldHaveTheArtifacts))
	sc.Step(b.Bind(SentenceJobsShouldBe, e.JobsShouldBe))
	sc.Step(b.Bind(SentenceJobsShouldBeExactly, e.JobsShouldBeExactly))
	sc.Step(b.Bind(SentenceJobShouldExist, e.JobShouldExist))
	sc.Step(b.Bind(SentenceJobStatusShouldBe, e.JobStatusShouldBe))
	sc.Step(b.Bind(SentenceJobShouldTakeAtMost, e.JobShouldTakeAtMost))
	sc.Step(b.Bind(SentenceJobShouldTakeAtLeast, e.JobShouldTakeAtLeast))
	sc.Step(b.Bind(SentenceJobLogShouldContain, e.JobLogShouldContain))
	sc.Step(b.Bind(SentenceJobLogShouldMatch, e.JobLogShouldMatch))
	sc.Step(b.Bind(SentenceJobShouldHaveAnArtifact, e.JobShouldHaveAnArtifact))
	sc.Step(b.Bind(SentenceJobShouldHaveTheArtifacts, e.JobShouldHaveTheArtifacts))

	not := e.Not()
	sc.Step(b.Bind(SentenceNoJobShouldExist, not.JobShouldExist))
	sc.Step(b.Bind(SentenceJobLogShouldNotContain, not.JobLogShouldContain))
	sc.Step(b.Bind(SentenceJobLogShouldNotMatch, not.JobLogShouldMatch))

	g, ok := e.(workflow.GitEngine)
	if !ok {
		sc.Step(b.Bind(SentenceWorkflowIsStartedOnMergeRequest, func(ctx context.Context) (context.Context, error) {
			return ctx, ErrNotGitEngine
		}))
		sc.Step(b.Bind(SentenceWorkflowShouldBeTriggered, notGitEngine))
		sc.Step(b.Bind(SentenceNoWorkflowShouldBeTriggered, notGitEngine))
		return
	}
	sc.Step(b.Bind(SentenceWorkflowIsStartedOnMergeRequest, g.WorkflowIsStartedOnMergeRequest))
	sc.Step(b.Bind(SentenceWorkflowShouldBeTriggered, g.WorkflowShouldBeTriggered))
	sc.Step(b.Bind(SentenceNoWorkflowShouldBeTriggered, g.NotGit().WorkflowShouldBeTriggered))
}

func notGitEngine(context.Context) error {
	return ErrNotGitEngine
}
