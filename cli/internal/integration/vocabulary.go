package integration

import (
	"context"
	"fmt"
	"strings"

	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/plugin-sdk/step"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

// keyword is the Gherkin keyword a sentence is usually written with; godog accepts any.
type keyword string

const (
	keywordGiven keyword = "Given"
	keywordWhen  keyword = "When"
	keywordThen  keyword = "Then"
)

// sentence declares one sentence of the language, and binds it to the workflow method
// that implements it, or to a closure that only maps its arguments to that method's.
// Only Sauron binds sentences; the providers implement the methods of
// integration/service and never see the vocabulary.
type sentence struct {
	// text is the sentence in the placeholder notation.
	text    string
	keyword keyword
	// description says what the sentence does or checks.
	description string
	// example is a step that matches text, written as in a scenario without its
	// keyword; a block follows on the next lines, indented by two spaces.
	example string
	// table is the columns of the sentence's {table}, which its decoder reads.
	table []step.Column
	// requires is what the engine must be to carry the sentence out.
	requires Requirement
	// bind is the scenario's method the sentence calls; the vocabulary's tests check
	// each method fits its sentence.
	bind func(Scope) runtime.Invoker
}

// decoders read the language's tables into the types the methods of
// integration/service take, so a table that is not valid fails the step before the
// method runs. A {status} needs none: service.Status unmarshals from text.
func decoders() []runtime.Option {
	return []runtime.Option{
		runtime.WithDecoder(service.ReadVariables),
		runtime.WithDecoder(service.ReadArtifacts),
		runtime.WithDecoder(service.ReadJobRows),
	}
}

// The sentences of Repository.
var (
	// sentenceProject is implemented by Repository.Project.
	sentenceProject = sentence{
		text:        `the project "{string}"`,
		keyword:     keywordGiven,
		description: "Names the project on the Git host the scenario works on: a GitLab project path or a GitHub owner/repository. Every other repository sentence needs it first.",
		example:     `the project "platform/payments-api"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.Project) },
	}
	// sentenceMergeRequestIsOpen is implemented by Repository.MergeRequestIsOpen.
	sentenceMergeRequestIsOpen = sentence{
		text:        `the merge request {int} is open`,
		keyword:     keywordGiven,
		description: "Works on an existing merge request, which must be open; its source branch becomes the branch the scenario works on, so no branch sentence may be used with it. Sauron never closes it.",
		example:     "the merge request 128 is open",
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.MergeRequestIsOpen) },
	}
	// sentenceBranch is implemented by Repository.Branch.
	sentenceBranch = sentence{
		text:        `the branch "{string}"`,
		keyword:     keywordGiven,
		description: "Works on an existing branch, in place: the scenario's commit stays in its history and the branch is never deleted. Fails if the branch does not exist.",
		example:     `the branch "develop"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.Branch) },
	}
	// sentenceNewBranch is implemented by Repository.NewBranch.
	sentenceNewBranch = sentence{
		text:        `a new branch "{string}" based on "{string}"`,
		keyword:     keywordGiven,
		description: "Works on a new branch from the base, created only by the scenario's commit or merge request; until then files are read from the base. The branch must not exist yet, and it is always deleted after the scenario.",
		example:     `a new branch "feature/sauron-login" based on "main"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.NewBranch) },
	}
	// sentenceNewBranchMatching is implemented by Repository.NewBranchMatching.
	sentenceNewBranchMatching = sentence{
		text:        `a new branch matching "{glob}" based on "{string}"`,
		keyword:     keywordGiven,
		description: "Works on a new branch from the base, named from the glob: each * becomes random letters and digits and each ? one, so runs never collide. Like any new branch, the scenario's commit or merge request creates it, and it is always deleted after the scenario.",
		example:     `a new branch matching "sauron/*" based on "main"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.NewBranchMatching) },
	}

	// sentenceFileIsStagedWith is implemented by Repository.FileIsStagedWith.
	sentenceFileIsStagedWith = sentence{
		text:        `the file "{string}" is staged with {docstring}`,
		keyword:     keywordGiven,
		description: "Stages the doc string as the whole content of the file, created if it does not exist, for the scenario's one commit. Name the branch or the merge request first; staging the same file again replaces that change.",
		example: `the file "config/app.yaml" is staged with:
  """yaml
  replicas: 2
  logLevel: debug
  """`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.FileIsStagedWith) },
	}
	// sentenceNpmPackageVersionIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceNpmPackageVersionIsStagedAs = sentence{
		text:        `the npm package version is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the version of the root package.json and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the npm package version is staged as "1.4.0"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(versionIsStaged(s.Driver, service.EcosystemNPM)) },
	}
	// sentenceNpmPackageVersionInIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceNpmPackageVersionInIsStagedAs = sentence{
		text:        `the npm package version in "{string}" is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the version of the package.json at the path and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the npm package version in "packages/web/package.json" is staged as "1.4.0"`,
		bind: func(s Scope) runtime.Invoker {
			return runtime.Method(versionInIsStaged(s.Driver, service.EcosystemNPM))
		},
	}
	// sentenceMavenProjectVersionIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceMavenProjectVersionIsStagedAs = sentence{
		text:        `the maven project version is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the project version of the root pom.xml and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the maven project version is staged as "2.1.0-SNAPSHOT"`,
		bind: func(s Scope) runtime.Invoker {
			return runtime.Method(versionIsStaged(s.Driver, service.EcosystemMaven))
		},
	}
	// sentenceMavenProjectVersionInIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceMavenProjectVersionInIsStagedAs = sentence{
		text:        `the maven project version in "{string}" is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the project version of the pom.xml at the path and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the maven project version in "services/billing/pom.xml" is staged as "2.1.0"`,
		bind: func(s Scope) runtime.Invoker {
			return runtime.Method(versionInIsStaged(s.Driver, service.EcosystemMaven))
		},
	}
	// sentenceGoVersionIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceGoVersionIsStagedAs = sentence{
		text:        `the go version is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the go directive of the root go.mod and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the go version is staged as "1.24"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(versionIsStaged(s.Driver, service.EcosystemGo)) },
	}
	// sentenceGoVersionInIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceGoVersionInIsStagedAs = sentence{
		text:        `the go version in "{string}" is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the go directive of the go.mod at the path and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the go version in "tools/go.mod" is staged as "1.24"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(versionInIsStaged(s.Driver, service.EcosystemGo)) },
	}
	// sentenceGoToolchainIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceGoToolchainIsStagedAs = sentence{
		text:        `the go toolchain is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the toolchain directive of the root go.mod and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the go toolchain is staged as "go1.24.2"`,
		bind: func(s Scope) runtime.Invoker {
			return runtime.Method(versionIsStaged(s.Driver, service.EcosystemGoToolchain))
		},
	}
	// sentenceGoToolchainInIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceGoToolchainInIsStagedAs = sentence{
		text:        `the go toolchain in "{string}" is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the toolchain directive of the go.mod at the path and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the go toolchain in "tools/go.mod" is staged as "go1.24.2"`,
		bind: func(s Scope) runtime.Invoker {
			return runtime.Method(versionInIsStaged(s.Driver, service.EcosystemGoToolchain))
		},
	}

	// sentenceCommitIsPushed is implemented by Repository.CommitIsPushed.
	sentenceCommitIsPushed = sentence{
		text:        `a commit is pushed`,
		keyword:     keywordWhen,
		description: "Makes the scenario's one commit of everything staged and pushes it to the branch the scenario works on, creating a new branch first; at least one change must be staged. On a merge request's source branch the Git event is a merge request event, otherwise a push.",
		example:     "a commit is pushed",
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.CommitIsPushed) },
	}

	// sentenceMergeRequestIsOpenedInto is implemented by Repository.MergeRequestIsOpenedInto.
	sentenceMergeRequestIsOpenedInto = sentence{
		text:        `a merge request is opened into "{string}"`,
		keyword:     keywordWhen,
		description: "Opens a merge request (a pull request on GitHub) from the branch the scenario works on into the target, committing any staged changes first; a new branch needs some. It is closed after the scenario unless execution.post_execution_cleanup.enabled is false.",
		example:     `a merge request is opened into "main"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.MergeRequestIsOpenedInto) },
	}
)

// The sentences of Engine.
var (
	// sentenceUsingWorkflow is implemented by Engine.UsingWorkflow.
	sentenceUsingWorkflow = sentence{
		text:        `using workflow "{glob}"`,
		keyword:     keywordGiven,
		description: "Selects the workflow by a glob over its name (a GitLab pipeline name, a GitHub Actions workflow name, an Argo workflow template): the one a start starts and the run the expectations check. Sauron never picks one when several match; an empty glob selects every run.",
		example:     `using workflow "release-*"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.UsingWorkflow) },
	}

	// sentenceWorkflowIsStartedOnBranch is implemented by Engine.WorkflowIsStartedOnBranch.
	sentenceWorkflowIsStartedOnBranch = sentence{
		text:        `the workflow is started on the branch`,
		keyword:     keywordWhen,
		description: "Starts the workflow on the branch the scenario works on, or on the repository's default branch when it names none (Argo needs a named branch). A new branch must have been created by a commit or a merge request first; a run still going after the scenario is canceled.",
		example:     "the workflow is started on the branch",
		bind: func(s Scope) runtime.Invoker {
			return runtime.Method(withoutVariables(s.Driver.WorkflowIsStartedOnBranch))
		},
	}
	// sentenceWorkflowIsStartedOnBranchWithVariables is implemented by Engine.WorkflowIsStartedOnBranch.
	sentenceWorkflowIsStartedOnBranchWithVariables = sentence{
		text:        `the workflow is started on the branch with the variables {table}`,
		keyword:     keywordWhen,
		table:       service.VariablesTable,
		description: "Starts the workflow on the branch, as the sentence without variables does, passing each row of the table: as inputs on GitHub, pipeline variables on GitLab, template parameters on Argo. The name column is required.",
		example: `the workflow is started on the branch with the variables:
  | name        | value   |
  | ENVIRONMENT | staging |
  | DRY_RUN     | true    |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.WorkflowIsStartedOnBranch) },
	}

	// sentenceWorkflowIsStartedOnCommit is implemented by Engine.WorkflowIsStartedOnCommit.
	sentenceWorkflowIsStartedOnCommit = sentence{
		text:        `the workflow is started on the commit`,
		keyword:     keywordWhen,
		description: "Starts the workflow on the commit the scenario made. GitLab and GitHub start it on the commit's branch and fail if the branch has moved past the commit; Argo receives the commit's SHA.",
		example:     "the workflow is started on the commit",
		bind: func(s Scope) runtime.Invoker {
			return runtime.Method(withoutVariables(s.Driver.WorkflowIsStartedOnCommit))
		},
	}
	// sentenceWorkflowIsStartedOnCommitWithVariables is implemented by Engine.WorkflowIsStartedOnCommit.
	sentenceWorkflowIsStartedOnCommitWithVariables = sentence{
		text:        `the workflow is started on the commit with the variables {table}`,
		keyword:     keywordWhen,
		table:       service.VariablesTable,
		description: "Starts the workflow on the commit, as the sentence without variables does, passing each row of the table: as inputs on GitHub, pipeline variables on GitLab, template parameters on Argo. The name column is required.",
		example: `the workflow is started on the commit with the variables:
  | name        | value   |
  | ENVIRONMENT | staging |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.WorkflowIsStartedOnCommit) },
	}

	// sentenceUserTriggersJob is implemented by Engine.UserTriggersJob.
	sentenceUserTriggersJob = sentence{
		text:        `a user triggers job "{string}"`,
		keyword:     keywordWhen,
		description: "Starts a job that waits for a person: GitLab plays the manual job, GitHub approves its deployment, Argo resumes the suspended step. It waits until the job is WAITING, and fails at once if the job reaches a final status first.",
		example:     `a user triggers job "deploy-production"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(userTriggersJob(s.Driver)) },
	}
	// sentenceUserTriggersJobWithVariables is implemented by Engine.UserTriggersJob.
	sentenceUserTriggersJobWithVariables = sentence{
		text:        `a user triggers job "{string}" with the variables {table}`,
		keyword:     keywordWhen,
		table:       service.VariablesTable,
		description: "Starts a job that waits for a person, as the sentence without variables does, passing each row of the table: as job variables on GitLab, the suspended step's outputs on Argo. GitHub approvals take no variables, so it fails there.",
		example: `a user triggers job "deploy-production" with the variables:
  | name    | value |
  | VERSION | 1.4.0 |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.UserTriggersJob) },
	}

	// sentenceWorkflowStatusShouldBe is implemented by Engine.WorkflowStatusShouldBe.
	sentenceWorkflowStatusShouldBe = sentence{
		text:        `the workflow status should be {status}`,
		keyword:     keywordThen,
		description: "Waits until the workflow has the status, up to the scenario timeout. It fails at once when the workflow ends with another status, or stops at WAITING for a person when another status is expected.",
		example:     "the workflow status should be SUCCEEDED",
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.WorkflowStatusShouldBe) },
	}
	// sentenceWorkflowShouldTakeAtMost is implemented by Engine.WorkflowShouldTakeAtMost.
	sentenceWorkflowShouldTakeAtMost = sentence{
		text:        `the workflow should take at most {duration}`,
		keyword:     keywordThen,
		description: "Waits until the workflow has finished, then checks it took no longer than the duration.",
		example:     "the workflow should take at most 15m",
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.WorkflowShouldTakeAtMost) },
	}
	// sentenceWorkflowShouldTakeAtLeast is implemented by Engine.WorkflowShouldTakeAtLeast.
	sentenceWorkflowShouldTakeAtLeast = sentence{
		text:        `the workflow should take at least {duration}`,
		keyword:     keywordThen,
		description: "Waits until the workflow has finished, then checks it took at least the duration.",
		example:     "the workflow should take at least 30s",
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.WorkflowShouldTakeAtLeast) },
	}
	// sentenceWorkflowShouldHaveAnArtifact is implemented by Engine.WorkflowShouldHaveAnArtifact.
	sentenceWorkflowShouldHaveAnArtifact = sentence{
		text:        `the workflow should have an artifact "{string}"`,
		keyword:     keywordThen,
		description: "Waits until the workflow has finished, then checks it has an artifact with the name (on Argo, a global output, which needs an artifact repository). GitLab keeps artifacts on jobs, so it fails there.",
		example:     `the workflow should have an artifact "test-report"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.WorkflowShouldHaveAnArtifact) },
	}
	// sentenceWorkflowShouldHaveTheArtifacts is implemented by Engine.WorkflowShouldHaveTheArtifacts.
	sentenceWorkflowShouldHaveTheArtifacts = sentence{
		text:        `the workflow should have the artifacts {table}`,
		keyword:     keywordThen,
		table:       service.ArtifactsTable,
		description: "Waits until the workflow has finished, then checks it has every artifact of the table's artifact column. GitLab keeps artifacts on jobs, so it fails there.",
		example: `the workflow should have the artifacts:
  | artifact      |
  | test-report   |
  | coverage-html |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.WorkflowShouldHaveTheArtifacts) },
	}

	// sentenceJobsShouldBe is implemented by Engine.JobsShouldBe.
	sentenceJobsShouldBe = sentence{
		text:        `the jobs should be {table}`,
		keyword:     keywordThen,
		table:       service.JobsTable,
		description: "Waits until every job of the table exists and matches each filled cell: runs after (started only once those jobs finished), stage (GitLab only), start (AUTO or MANUAL) and status; other jobs may exist. Only name is required, and the step fails at once when a row can no longer hold.",
		example: `the jobs should be:
  | name   | runs after  | start  | status    |
  | build  |             | AUTO   | SUCCEEDED |
  | test   | build       | AUTO   | SUCCEEDED |
  | deploy | build, test | MANUAL | WAITING   |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.JobsShouldBe) },
	}
	// sentenceJobsShouldBeExactly is implemented by Engine.JobsShouldBeExactly.
	sentenceJobsShouldBeExactly = sentence{
		text:        `the jobs should be exactly {table}`,
		keyword:     keywordThen,
		table:       service.JobsTable,
		description: "Checks the jobs as the jobs table does, and fails when the workflow has a job no row names.",
		example: `the jobs should be exactly:
  | name  | status    |
  | lint  | SUCCEEDED |
  | build | SUCCEEDED |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.JobsShouldBeExactly) },
	}

	// sentenceJobShouldExist is implemented by Engine.JobShouldExist.
	sentenceJobShouldExist = sentence{
		text:        `job "{string}" should exist`,
		keyword:     keywordThen,
		description: "Waits until the workflow has a job with the name. A matrix job's name covers every member; \"unit-test[linux, 18]\" names one.",
		example:     `job "unit-test" should exist`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.JobShouldExist) },
	}
	// sentenceNoJobShouldExist is implemented by Engine.NoJobShouldExist.
	sentenceNoJobShouldExist = sentence{
		text:        `no job "{string}" should exist`,
		keyword:     keywordThen,
		description: "Waits for the workflow, then checks once that it has no job with the name, since the engine creates a workflow's jobs with it.",
		example:     `no job "deploy-production" should exist`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.NoJobShouldExist) },
	}
	// sentenceJobStatusShouldBe is implemented by Engine.JobStatusShouldBe.
	sentenceJobStatusShouldBe = sentence{
		text:        `job "{string}" status should be {status}`,
		keyword:     keywordThen,
		description: "Waits until the job has the status, failing at once when it ends with another or stops at WAITING for a person. Every member of a matrix job must reach it; \"unit-test[linux, 18]\" names one member.",
		example:     `job "unit-test" status should be SUCCEEDED`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.JobStatusShouldBe) },
	}
	// sentenceJobShouldTakeAtMost is implemented by Engine.JobShouldTakeAtMost.
	sentenceJobShouldTakeAtMost = sentence{
		text:        `job "{string}" should take at most {duration}`,
		keyword:     keywordThen,
		description: "Waits until the job, every member of a matrix job, has finished, then checks it took no longer than the duration.",
		example:     `job "build" should take at most 5m`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.JobShouldTakeAtMost) },
	}
	// sentenceJobShouldTakeAtLeast is implemented by Engine.JobShouldTakeAtLeast.
	sentenceJobShouldTakeAtLeast = sentence{
		text:        `job "{string}" should take at least {duration}`,
		keyword:     keywordThen,
		description: "Waits until the job, every member of a matrix job, has finished, then checks it took at least the duration.",
		example:     `job "integration-test" should take at least 1m`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.JobShouldTakeAtLeast) },
	}
	// sentenceJobLogShouldContain is implemented by Engine.JobLogShouldContain.
	sentenceJobLogShouldContain = sentence{
		text:        `job "{string}" log should contain "{string}"`,
		keyword:     keywordThen,
		description: "Holds as soon as the job's log contains the text, and fails if the job finishes without it.",
		example:     `job "publish" log should contain "Published 1.4.0"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.JobLogShouldContain) },
	}
	// sentenceJobLogShouldNotContain is implemented by Engine.JobLogShouldNotContain.
	sentenceJobLogShouldNotContain = sentence{
		text:        `job "{string}" log should not contain "{string}"`,
		keyword:     keywordThen,
		description: "Fails as soon as the job's log contains the text, and holds once the job has finished without it.",
		example:     `job "unit-test" log should not contain "FAIL"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.JobLogShouldNotContain) },
	}
	// sentenceJobLogShouldMatch is implemented by Engine.JobLogShouldMatch.
	sentenceJobLogShouldMatch = sentence{
		text:        `job "{string}" log should match "{regexp}"`,
		keyword:     keywordThen,
		description: "Holds as soon as the job's log matches the regular expression (Go RE2 syntax), and fails if the job finishes without a match.",
		example:     `job "unit-test" log should match "coverage: \d+\.\d+% of statements"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.JobLogShouldMatch) },
	}
	// sentenceJobLogShouldNotMatch is implemented by Engine.JobLogShouldNotMatch.
	sentenceJobLogShouldNotMatch = sentence{
		text:        `job "{string}" log should not match "{regexp}"`,
		keyword:     keywordThen,
		description: "Fails as soon as the job's log matches the regular expression (Go RE2 syntax), and holds once the job has finished without a match.",
		example:     `job "unit-test" log should not match "panic: .+"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.JobLogShouldNotMatch) },
	}
	// sentenceJobShouldHaveAnArtifact is implemented by Engine.JobShouldHaveAnArtifact.
	sentenceJobShouldHaveAnArtifact = sentence{
		text:        `job "{string}" should have an artifact "{string}"`,
		keyword:     keywordThen,
		description: "Waits until the job has finished, then checks it has the artifact: a file path among its artifacts on GitLab, an output artifact on Argo. GitHub ties artifacts to the workflow, so it fails there.",
		example:     `job "build" should have an artifact "dist/app.tar.gz"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.JobShouldHaveAnArtifact) },
	}
	// sentenceJobShouldHaveTheArtifacts is implemented by Engine.JobShouldHaveTheArtifacts.
	sentenceJobShouldHaveTheArtifacts = sentence{
		text:        `job "{string}" should have the artifacts {table}`,
		keyword:     keywordThen,
		table:       service.ArtifactsTable,
		description: "Waits until the job has finished, then checks it has every artifact of the table's artifact column. GitHub ties artifacts to the workflow, so it fails there.",
		example: `job "build" should have the artifacts:
  | artifact        |
  | dist/app.tar.gz |
  | dist/checksums  |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Driver.JobShouldHaveTheArtifacts) },
	}
)

// The sentences of GitEngine.
var (
	// sentenceWorkflowIsStartedOnMergeRequest is implemented by GitEngine.WorkflowIsStartedOnMergeRequest.
	sentenceWorkflowIsStartedOnMergeRequest = sentence{
		text:        `the workflow is started on the merge request`,
		keyword:     keywordWhen,
		description: "Starts a merge request pipeline for the scenario's merge request, opened or named before. Git engines only, the repository's own CI; GitHub cannot start a run on a pull request, so push a commit to it instead.",
		example:     "the workflow is started on the merge request",
		requires:    GitEngine,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(gitEngine(s).WorkflowIsStartedOnMergeRequest) },
	}
	// sentenceWorkflowShouldBeTriggered is implemented by GitEngine.WorkflowShouldBeTriggered.
	sentenceWorkflowShouldBeTriggered = sentence{
		text:        `a workflow should be triggered`,
		keyword:     keywordThen,
		description: "Waits until the engine has started a workflow on the scenario's last Git event, a push or a merge request, up to the scenario timeout. Git engines only, the repository's own CI.",
		example:     "a workflow should be triggered",
		requires:    GitEngine,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(gitEngine(s).WorkflowShouldBeTriggered) },
	}
	// sentenceNoWorkflowShouldBeTriggered is implemented by GitEngine.NoWorkflowShouldBeTriggered.
	sentenceNoWorkflowShouldBeTriggered = sentence{
		text:        `no workflow should be triggered`,
		keyword:     keywordThen,
		description: "Holds when no workflow appears on the scenario's last Git event before the scenario timeout, so it waits out the remaining time; it fails as soon as one appears. Git engines only, the repository's own CI.",
		example:     "no workflow should be triggered",
		requires:    GitEngine,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(gitEngine(s).NoWorkflowShouldBeTriggered) },
	}
)

// core is every sentence of the language, in declaration order.
var core = []sentence{
	sentenceProject,
	sentenceMergeRequestIsOpen,
	sentenceBranch,
	sentenceNewBranch,
	sentenceNewBranchMatching,
	sentenceFileIsStagedWith,
	sentenceNpmPackageVersionIsStagedAs,
	sentenceNpmPackageVersionInIsStagedAs,
	sentenceMavenProjectVersionIsStagedAs,
	sentenceMavenProjectVersionInIsStagedAs,
	sentenceGoVersionIsStagedAs,
	sentenceGoVersionInIsStagedAs,
	sentenceGoToolchainIsStagedAs,
	sentenceGoToolchainInIsStagedAs,
	sentenceCommitIsPushed,
	sentenceMergeRequestIsOpenedInto,
	sentenceUsingWorkflow,
	sentenceWorkflowIsStartedOnBranch,
	sentenceWorkflowIsStartedOnBranchWithVariables,
	sentenceWorkflowIsStartedOnCommit,
	sentenceWorkflowIsStartedOnCommitWithVariables,
	sentenceUserTriggersJob,
	sentenceUserTriggersJobWithVariables,
	sentenceWorkflowStatusShouldBe,
	sentenceWorkflowShouldTakeAtMost,
	sentenceWorkflowShouldTakeAtLeast,
	sentenceWorkflowShouldHaveAnArtifact,
	sentenceWorkflowShouldHaveTheArtifacts,
	sentenceJobsShouldBe,
	sentenceJobsShouldBeExactly,
	sentenceJobShouldExist,
	sentenceNoJobShouldExist,
	sentenceJobStatusShouldBe,
	sentenceJobShouldTakeAtMost,
	sentenceJobShouldTakeAtLeast,
	sentenceJobLogShouldContain,
	sentenceJobLogShouldNotContain,
	sentenceJobLogShouldMatch,
	sentenceJobLogShouldNotMatch,
	sentenceJobShouldHaveAnArtifact,
	sentenceJobShouldHaveTheArtifacts,
	sentenceWorkflowIsStartedOnMergeRequest,
	sentenceWorkflowShouldBeTriggered,
	sentenceNoWorkflowShouldBeTriggered,
}

// coreSource is the Source of Sauron's own sentences.
type coreSource struct{}

func (coreSource) Definitions(_ context.Context, types runtime.Types) ([]Definition, error) {
	columns := columnTypes()
	out := make([]Definition, 0, len(core))
	for _, s := range core {
		e, err := expression.Parse(s.text)
		if err != nil {
			return nil, fmt.Errorf("integration: %w", err)
		}
		d, err := runtime.Declare(e, types)
		if err != nil {
			return nil, fmt.Errorf("integration: %w", err)
		}
		def := Definition{
			Keyword: string(s.keyword), Text: s.text, Description: s.description, Example: s.example,
			Source: sourceCore, Declaration: d, Requires: s.requires, Bind: s.bind,
		}
		for _, c := range s.table {
			t, ok := columns[c.Name]
			if !ok {
				t = "string"
			}
			def.Columns = append(def.Columns, Column{Name: c.Name, Required: c.Required, Type: t})
		}
		out = append(out, def)
	}
	return out, nil
}

// columnTypes are the placeholder types of the table columns whose cells the decoders
// check; every other column is text.
func columnTypes() map[string]string {
	modes := make([]string, len(service.StartModes))
	for i, m := range service.StartModes {
		modes[i] = string(m)
	}
	return map[string]string{"start": "enum:" + strings.Join(modes, ","), "status": "status"}
}

// gitEngine is s's engine as a GitEngine; Catalog.Bind binds a sentence that requires
// one only to an engine that is.
func gitEngine(s Scope) service.GitEngine {
	g, _ := s.Driver.(service.GitEngine)
	return g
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

// userTriggersJob binds the form of a trigger with no variables table.
func userTriggersJob(e service.Engine) func(context.Context, string) (context.Context, error) {
	return func(ctx context.Context, job string) (context.Context, error) {
		return e.UserTriggersJob(ctx, job, nil)
	}
}
