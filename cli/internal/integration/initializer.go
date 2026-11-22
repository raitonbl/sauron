package integration

import (
	"context"
	"errors"
	"fmt"

	"github.com/cucumber/godog"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/integration/binding"
	"github.com/delfimarime/hecate/cli/internal/integration/builtin"
	"github.com/delfimarime/hecate/cli/internal/integration/dynamic"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
	"github.com/delfimarime/hecate/cli/internal/integration/provider"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/undo"
	"github.com/delfimarime/hecate/cli/internal/integration/state"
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
	driver builtin.DriverFactory, rc dynamic.RunContext, cfg config.Configuration,
) Initializer {
	return func(sc *godog.ScenarioContext) {
		var problems []error
		shared := state.New()
		b := binding.NewBinder(
			dynamic.Resolver(shared, rc),
			append(decoders(), binding.WithStepScope(shared.Open, shared.Seal))...,
		)
		if d, err := driver(shared); err != nil {
			problems = append(problems, fmt.Errorf("integration: %w", err))
		} else {
			bindToEngine(sc, binder{b}, d)
			bindToRepository(sc, binder{b}, d)
			sc.After(cleanup(d, undo.Options{MergeRequests: cfg.Execution.PostExecutionCleanup.Enabled}))
		}
		registry.BindTo(sc, b, shared)
		if err := errors.Join(problems...); err != nil {
			logger.Error("the scenario could not be bound", zap.Error(err))
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) { return ctx, err })
		}
	}
}

// cleanup undoes what the scenario created once it has run, passed or not: always the
// branches and the unfinished runs, the merge requests as opts says. Its ctx is cut from
// the scenario's cancellation, so a scenario that ran out of time or was interrupted
// still cleans up.
func cleanup(d builtin.Driver, opts undo.Options) godog.AfterScenarioHook {
	return func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		if err := d.Cleanup(context.WithoutCancel(ctx), opts); err != nil {
			return ctx, fmt.Errorf("integration: cleanup: %w", err)
		}
		return ctx, nil
	}
}

func bindToRepository(sc stepRegistry, b binder, r provider.Repository) {
	sc.Step(b.Bind(SentenceProject, r.Project))
	sc.Step(b.Bind(SentenceMergeRequestIsOpen, r.MergeRequestIsOpen))
	sc.Step(b.Bind(SentenceBranch, r.Branch))
	sc.Step(b.Bind(SentenceNewBranch, r.NewBranch))
	sc.Step(b.Bind(SentenceNewBranchMatching, r.NewBranchMatching))
	sc.Step(b.Bind(SentenceFileIsStagedWith, r.FileIsStagedWith))
	sc.Step(b.Bind(SentenceNpmPackageVersionIsStagedAs, versionIsStaged(r, provider.EcosystemNPM)))
	sc.Step(b.Bind(SentenceNpmPackageVersionInIsStagedAs, versionInIsStaged(r, provider.EcosystemNPM)))
	sc.Step(b.Bind(SentenceMavenProjectVersionIsStagedAs, versionIsStaged(r, provider.EcosystemMaven)))
	sc.Step(b.Bind(SentenceMavenProjectVersionInIsStagedAs, versionInIsStaged(r, provider.EcosystemMaven)))
	sc.Step(b.Bind(SentenceGoVersionIsStagedAs, versionIsStaged(r, provider.EcosystemGo)))
	sc.Step(b.Bind(SentenceGoVersionInIsStagedAs, versionInIsStaged(r, provider.EcosystemGo)))
	sc.Step(b.Bind(SentenceGoToolchainIsStagedAs, versionIsStaged(r, provider.EcosystemGoToolchain)))
	sc.Step(b.Bind(SentenceGoToolchainInIsStagedAs, versionInIsStaged(r, provider.EcosystemGoToolchain)))
	sc.Step(b.Bind(SentenceCommitIsPushed, r.CommitIsPushed))
	sc.Step(b.Bind(SentenceMergeRequestIsOpenedInto, r.MergeRequestIsOpenedInto))
}

func bindToEngine(sc stepRegistry, b binder, e provider.Engine) {
	sc.Step(b.Bind(SentenceUsingWorkflow, e.UsingWorkflow))
	sc.Step(b.Bind(SentenceWorkflowIsStartedOnBranch, withoutVariables(e.WorkflowIsStartedOnBranch)))
	sc.Step(b.Bind(SentenceWorkflowIsStartedOnBranchWithVariables, e.WorkflowIsStartedOnBranch))
	sc.Step(b.Bind(SentenceWorkflowIsStartedOnCommit, withoutVariables(e.WorkflowIsStartedOnCommit)))
	sc.Step(b.Bind(SentenceWorkflowIsStartedOnCommitWithVariables, e.WorkflowIsStartedOnCommit))
	sc.Step(b.Bind(SentenceUserTriggersJob, func(ctx context.Context, job string) (context.Context, error) {
		return e.UserTriggersJob(ctx, job, nil)
	}))
	sc.Step(b.Bind(SentenceUserTriggersJobWithVariables, e.UserTriggersJob))
	sc.Step(b.Bind(SentenceWorkflowStatusShouldBe, e.WorkflowStatusShouldBe))
	sc.Step(b.Bind(SentenceWorkflowShouldTakeAtMost, e.WorkflowShouldTakeAtMost))
	sc.Step(b.Bind(SentenceWorkflowShouldTakeAtLeast, e.WorkflowShouldTakeAtLeast))
	sc.Step(b.Bind(SentenceWorkflowShouldHaveAnArtifact, e.WorkflowShouldHaveAnArtifact))
	sc.Step(b.Bind(SentenceWorkflowShouldHaveTheArtifacts, e.WorkflowShouldHaveTheArtifacts))
	sc.Step(b.Bind(SentenceJobsShouldBe, e.JobsShouldBe))
	sc.Step(b.Bind(SentenceJobsShouldBeExactly, e.JobsShouldBeExactly))
	sc.Step(b.Bind(SentenceJobShouldExist, e.JobShouldExist))
	sc.Step(b.Bind(SentenceNoJobShouldExist, e.NoJobShouldExist))
	sc.Step(b.Bind(SentenceJobStatusShouldBe, e.JobStatusShouldBe))
	sc.Step(b.Bind(SentenceJobShouldTakeAtMost, e.JobShouldTakeAtMost))
	sc.Step(b.Bind(SentenceJobShouldTakeAtLeast, e.JobShouldTakeAtLeast))
	sc.Step(b.Bind(SentenceJobLogShouldContain, e.JobLogShouldContain))
	sc.Step(b.Bind(SentenceJobLogShouldNotContain, e.JobLogShouldNotContain))
	sc.Step(b.Bind(SentenceJobLogShouldMatch, e.JobLogShouldMatch))
	sc.Step(b.Bind(SentenceJobLogShouldNotMatch, e.JobLogShouldNotMatch))
	sc.Step(b.Bind(SentenceJobShouldHaveAnArtifact, e.JobShouldHaveAnArtifact))
	sc.Step(b.Bind(SentenceJobShouldHaveTheArtifacts, e.JobShouldHaveTheArtifacts))

	g, ok := e.(provider.GitEngine)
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
	sc.Step(b.Bind(SentenceNoWorkflowShouldBeTriggered, g.NoWorkflowShouldBeTriggered))
}

func notGitEngine(context.Context) error {
	return ErrNotGitEngine
}

// versionIsStaged binds a staging sentence that names no path: the root manifest.
func versionIsStaged(r provider.Repository, eco provider.Ecosystem) func(context.Context, string) (context.Context, error) {
	return func(ctx context.Context, version string) (context.Context, error) {
		return r.VersionIsStaged(ctx, eco, "", version)
	}
}

// versionInIsStaged binds a staging sentence that names the manifest's path.
func versionInIsStaged(r provider.Repository, eco provider.Ecosystem) func(context.Context, string, string) (context.Context, error) {
	return func(ctx context.Context, path, version string) (context.Context, error) {
		return r.VersionIsStaged(ctx, eco, path, version)
	}
}

// withoutVariables binds the form of an action whose sentence has no variables table.
func withoutVariables(action func(context.Context, []provider.Variable) (context.Context, error)) func(context.Context) (context.Context, error) {
	return func(ctx context.Context) (context.Context, error) {
		return action(ctx, nil)
	}
}
