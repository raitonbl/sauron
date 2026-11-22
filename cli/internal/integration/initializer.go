package integration

import (
	"context"
	"errors"
	"fmt"

	"github.com/cucumber/godog"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/integration/builtin"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
	"github.com/delfimarime/hecate/cli/internal/integration/service"
	"github.com/delfimarime/hecate/cli/internal/integration/service/lifecycle"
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
	driver builtin.DriverFactory, rc runtime.RunContext,
	cfg config.Configuration,
) Initializer {
	return func(sc *godog.ScenarioContext) {
		var problems []error
		shared := runtime.NewState()
		b := runtime.NewBinder(
			runtime.NewResolver(shared, rc),
			append(decoders(), runtime.WithStepScope(shared.Open, shared.Seal))...,
		)
		if d, err := driver(shared); err != nil {
			problems = append(problems, fmt.Errorf("integration: %w", err))
		} else {
			bindToEngine(sc, binder{b}, d)
			bindToRepository(sc, binder{b}, d)
			sc.After(cleanup(d, lifecycle.UndoOptions{MergeRequests: cfg.Execution.PostExecutionCleanup.Enabled}))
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
func cleanup(d builtin.Driver, opts lifecycle.UndoOptions) godog.AfterScenarioHook {
	return func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		if err := d.Cleanup(context.WithoutCancel(ctx), opts); err != nil {
			return ctx, fmt.Errorf("integration: cleanup: %w", err)
		}
		return ctx, nil
	}
}

func bindToRepository(sc stepRegistry, b binder, r service.Repository) {
	sc.Step(b.Bind(sentenceProject, r.Project))
	sc.Step(b.Bind(sentenceMergeRequestIsOpen, r.MergeRequestIsOpen))
	sc.Step(b.Bind(sentenceBranch, r.Branch))
	sc.Step(b.Bind(sentenceNewBranch, r.NewBranch))
	sc.Step(b.Bind(sentenceNewBranchMatching, r.NewBranchMatching))
	sc.Step(b.Bind(sentenceFileIsStagedWith, r.FileIsStagedWith))
	sc.Step(b.Bind(sentenceNpmPackageVersionIsStagedAs, versionIsStaged(r, service.EcosystemNPM)))
	sc.Step(b.Bind(sentenceNpmPackageVersionInIsStagedAs, versionInIsStaged(r, service.EcosystemNPM)))
	sc.Step(b.Bind(sentenceMavenProjectVersionIsStagedAs, versionIsStaged(r, service.EcosystemMaven)))
	sc.Step(b.Bind(sentenceMavenProjectVersionInIsStagedAs, versionInIsStaged(r, service.EcosystemMaven)))
	sc.Step(b.Bind(sentenceGoVersionIsStagedAs, versionIsStaged(r, service.EcosystemGo)))
	sc.Step(b.Bind(sentenceGoVersionInIsStagedAs, versionInIsStaged(r, service.EcosystemGo)))
	sc.Step(b.Bind(sentenceGoToolchainIsStagedAs, versionIsStaged(r, service.EcosystemGoToolchain)))
	sc.Step(b.Bind(sentenceGoToolchainInIsStagedAs, versionInIsStaged(r, service.EcosystemGoToolchain)))
	sc.Step(b.Bind(sentenceCommitIsPushed, r.CommitIsPushed))
	sc.Step(b.Bind(sentenceMergeRequestIsOpenedInto, r.MergeRequestIsOpenedInto))
}

func bindToEngine(sc stepRegistry, b binder, e service.Engine) {
	sc.Step(b.Bind(sentenceUsingWorkflow, e.UsingWorkflow))
	sc.Step(b.Bind(sentenceWorkflowIsStartedOnBranch, withoutVariables(e.WorkflowIsStartedOnBranch)))
	sc.Step(b.Bind(sentenceWorkflowIsStartedOnBranchWithVariables, e.WorkflowIsStartedOnBranch))
	sc.Step(b.Bind(sentenceWorkflowIsStartedOnCommit, withoutVariables(e.WorkflowIsStartedOnCommit)))
	sc.Step(b.Bind(sentenceWorkflowIsStartedOnCommitWithVariables, e.WorkflowIsStartedOnCommit))
	sc.Step(b.Bind(sentenceUserTriggersJob, func(ctx context.Context, job string) (context.Context, error) {
		return e.UserTriggersJob(ctx, job, nil)
	}))
	sc.Step(b.Bind(sentenceUserTriggersJobWithVariables, e.UserTriggersJob))
	sc.Step(b.Bind(sentenceWorkflowStatusShouldBe, e.WorkflowStatusShouldBe))
	sc.Step(b.Bind(sentenceWorkflowShouldTakeAtMost, e.WorkflowShouldTakeAtMost))
	sc.Step(b.Bind(sentenceWorkflowShouldTakeAtLeast, e.WorkflowShouldTakeAtLeast))
	sc.Step(b.Bind(sentenceWorkflowShouldHaveAnArtifact, e.WorkflowShouldHaveAnArtifact))
	sc.Step(b.Bind(sentenceWorkflowShouldHaveTheArtifacts, e.WorkflowShouldHaveTheArtifacts))
	sc.Step(b.Bind(sentenceJobsShouldBe, e.JobsShouldBe))
	sc.Step(b.Bind(sentenceJobsShouldBeExactly, e.JobsShouldBeExactly))
	sc.Step(b.Bind(sentenceJobShouldExist, e.JobShouldExist))
	sc.Step(b.Bind(sentenceNoJobShouldExist, e.NoJobShouldExist))
	sc.Step(b.Bind(sentenceJobStatusShouldBe, e.JobStatusShouldBe))
	sc.Step(b.Bind(sentenceJobShouldTakeAtMost, e.JobShouldTakeAtMost))
	sc.Step(b.Bind(sentenceJobShouldTakeAtLeast, e.JobShouldTakeAtLeast))
	sc.Step(b.Bind(sentenceJobLogShouldContain, e.JobLogShouldContain))
	sc.Step(b.Bind(sentenceJobLogShouldNotContain, e.JobLogShouldNotContain))
	sc.Step(b.Bind(sentenceJobLogShouldMatch, e.JobLogShouldMatch))
	sc.Step(b.Bind(sentenceJobLogShouldNotMatch, e.JobLogShouldNotMatch))
	sc.Step(b.Bind(sentenceJobShouldHaveAnArtifact, e.JobShouldHaveAnArtifact))
	sc.Step(b.Bind(sentenceJobShouldHaveTheArtifacts, e.JobShouldHaveTheArtifacts))

	g, isGit := e.(service.GitEngine)
	for _, gb := range gitBindings {
		var fn any = notGitEngine
		if isGit {
			fn = gb.bind(g)
		}
		sc.Step(b.Bind(gb.sentence, fn))
	}
}

func notGitEngine(ctx context.Context) (context.Context, error) {
	return ctx, ErrNotGitEngine
}

// versionIsStaged binds a staging sentence that names no path: the root manifest.
func versionIsStaged(r service.Repository, eco service.Ecosystem) func(context.Context, string) (context.Context, error) {
	return func(ctx context.Context, version string) (context.Context, error) {
		return r.VersionIsStaged(ctx, eco, "", version)
	}
}

// versionInIsStaged binds a staging sentence that names the manifest's path.
func versionInIsStaged(r service.Repository, eco service.Ecosystem) func(context.Context, string, string) (context.Context, error) {
	return func(ctx context.Context, path, version string) (context.Context, error) {
		return r.VersionIsStaged(ctx, eco, path, version)
	}
}

// withoutVariables binds the form of an action whose sentence has no variables table.
func withoutVariables(action func(context.Context, []service.Variable) (context.Context, error)) func(context.Context) (context.Context, error) {
	return func(ctx context.Context) (context.Context, error) {
		return action(ctx, nil)
	}
}
