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
		runtime.WithDecoder(service.ReadEntries),
		runtime.WithDecoder(service.ReadHeaders),
		runtime.WithDecoder(service.ReadLabels),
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
		description: "Sets the version of the root package.json and stages the file for the scenario's one commit, leaving the rest unchanged. The package-lock.json or npm-shrinkwrap.json beside it, when present, gets the same version and is staged with it. The file must exist on the branch, which must be named first.",
		example:     `the npm package version is staged as "1.4.0"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(versionIsStaged(s.Driver, service.EcosystemNPM)) },
	}
	// sentenceNpmPackageVersionInIsStagedAs is implemented by Repository.VersionIsStaged.
	sentenceNpmPackageVersionInIsStagedAs = sentence{
		text:        `the npm package version in "{string}" is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the version of the package.json at the path and stages the file for the scenario's one commit, leaving the rest unchanged. The package-lock.json or npm-shrinkwrap.json beside it, when present, gets the same version and is staged with it. The file must exist on the branch, which must be named first.",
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

// algorithm is the placeholder of a checksum algorithm.
var algorithm = "{enum:" + strings.Join(algorithmNames(), ",") + "}"

func algorithmNames() []string {
	names := make([]string, len(service.Algorithms))
	for i, a := range service.Algorithms {
		names[i] = string(a)
	}
	return names
}

// The sentences of Downloader.
var (
	// sentenceFileIsDownloaded is implemented by Downloader.FileIsDownloaded.
	sentenceFileIsDownloaded = sentence{
		text:        `the file "{url}" is downloaded as "{string}"`,
		keyword:     keywordWhen,
		description: "Downloads the URL as a scenario file named by the alias, which later steps, {{ .Files.<alias> }} and plugins use. A URL the scenario has already downloaded is reused; the matching server of http.servers gives the credentials, and transport errors, 5xx and 429 are retried up to http.download.max_attempts.",
		example:     `the file "https://downloads.example.com/app/1.4.0/app-linux-amd64.zip" is downloaded as "app"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(withoutHeaders(s.Tools.FileIsDownloaded)) },
	}
	// sentenceFileIsDownloadedWithHeaders is implemented by Downloader.FileIsDownloaded.
	sentenceFileIsDownloadedWithHeaders = sentence{
		text:        `the file "{url}" is downloaded as "{string}" with the headers {table}`,
		keyword:     keywordWhen,
		table:       service.HeadersTable,
		description: "Downloads the URL as the sentence without headers does, sending each row of the table as a request header; the same URL with other headers is another download. The header column is required, and credentials are refused: Authorization, Proxy-Authorization, Cookie and any header the server's security sets.",
		example: `the file "https://downloads.example.com/app/1.4.0/app.zip" is downloaded as "app" with the headers:
  | header | value           |
  | Accept | application/zip |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.FileIsDownloaded) },
	}
	// sentenceFileIsDownloadedAgain is implemented by Downloader.FileIsDownloadedAgain.
	sentenceFileIsDownloadedAgain = sentence{
		text:        `the file "{url}" is downloaded again as "{string}"`,
		keyword:     keywordWhen,
		description: "Downloads the URL again, into a new file the alias then names, even when the scenario has downloaded it before: for a file that changes during the scenario.",
		example:     `the file "https://downloads.example.com/app/latest/app.zip" is downloaded again as "latest"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(withoutHeaders(s.Tools.FileIsDownloadedAgain)) },
	}
	// sentenceFileIsDownloadedAgainWithHeaders is implemented by Downloader.FileIsDownloadedAgain.
	sentenceFileIsDownloadedAgainWithHeaders = sentence{
		text:        `the file "{url}" is downloaded again as "{string}" with the headers {table}`,
		keyword:     keywordWhen,
		table:       service.HeadersTable,
		description: "Downloads the URL again, as the sentence without headers does, sending each row of the table as a request header. The header column is required, and credentials are refused.",
		example: `the file "https://downloads.example.com/app/latest/app.zip" is downloaded again as "latest" with the headers:
  | header | value           |
  | Accept | application/zip |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.FileIsDownloadedAgain) },
	}
)

// The sentences of Checksum.
var (
	// sentenceFileShouldHaveChecksum is implemented by Checksum.FileShouldHaveChecksum.
	sentenceFileShouldHaveChecksum = sentence{
		text:        `file "{string}" should have the ` + algorithm + ` checksum "{string}"`,
		keyword:     keywordThen,
		description: "Checks the scenario file named by the alias has the digest, computed with the algorithm; the digest is hex, in any case.",
		example:     `file "app" should have the sha256 checksum "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.FileShouldHaveChecksum) },
	}
	// sentenceFileShouldMatchChecksumFile is implemented by Checksum.FileShouldMatchChecksumFile.
	sentenceFileShouldMatchChecksumFile = sentence{
		text:        `file "{string}" should match the checksum file "{string}"`,
		keyword:     keywordThen,
		description: "Checks the scenario file against a checksum file, named by its alias or by a URL downloaded on first use: a bare digest, sha256sum lines or the BSD form, matched on the file's original name. The digest's length gives the algorithm.",
		example:     `file "app" should match the checksum file "https://downloads.example.com/app/1.4.0/SHA256SUMS"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.FileShouldMatchChecksumFile) },
	}
	// sentenceChecksumIsSaved is implemented by Checksum.ChecksumIsSaved.
	sentenceChecksumIsSaved = sentence{
		text:        `the ` + algorithm + ` checksum of file "{string}" is saved as "{string}"`,
		keyword:     keywordWhen,
		description: "Saves the lowercase hex digest of the scenario file, computed with the algorithm, as the value, which later steps read as {{ .Values.<name> }}.",
		example:     `the sha256 checksum of file "app" is saved as "appDigest"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ChecksumIsSaved) },
	}
)

// The sentences of Archive.
var (
	// sentenceArchiveShouldContainEntry is implemented by Archive.ArchiveShouldContainEntry.
	sentenceArchiveShouldContainEntry = sentence{
		text:        `archive "{string}" should contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the archive, a scenario file named by its alias, has a file entry with exactly the path. The format is detected from the file's bytes: zip (and so jar, war, ear, apk and the rest of the zip family, even behind a prefix), and tar, plain or compressed with gzip, zstd, xz, bzip2, lz4, snappy, MinLZ or brotli (brotli has no magic number: when its first bytes do not show it, as incompressible content's do not, only a file named *.br is taken for it); a compressed file that holds no tar is one entry. Directory entries are ignored, and an archive with an entry that leaves it (.., an absolute path) or that is a symbolic link, a hard link, a device or a named pipe is refused.",
		example:     `archive "app" should contain "bin/app"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveShouldContainEntry) },
	}
	// sentenceArchiveShouldNotContainEntry is implemented by Archive.ArchiveShouldNotContainEntry.
	sentenceArchiveShouldNotContainEntry = sentence{
		text:        `archive "{string}" should not contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the archive, a scenario file named by its alias, has no file entry with the path.",
		example:     `archive "app" should not contain ".env"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveShouldNotContainEntry) },
	}
	// sentenceArchiveShouldContain is implemented by Archive.ArchiveShouldContain.
	sentenceArchiveShouldContain = sentence{
		text:        `archive "{string}" should contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks each row of the table matches at least one file entry of the archive: one whose path the entry glob matches and, when the cells are filled, with that size and sha256. Only entry is required; directory entries are ignored, and archive.max_entries and archive.max_extracted_size bound what is read.",
		example: `archive "app" should contain:
  | entry          | size  |
  | bin/app        | 12MiB |
  | config/*.yaml  |       |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveShouldContain) },
	}
	// sentenceArchiveShouldContainExactly is implemented by Archive.ArchiveShouldContainExactly.
	sentenceArchiveShouldContainExactly = sentence{
		text:        `archive "{string}" should contain exactly {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks the archive as the entries table does, and fails when a file entry matches no row.",
		example: `archive "app" should contain exactly:
  | entry     |
  | bin/app   |
  | README.md |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveShouldContainExactly) },
	}
	// sentenceArchiveShouldNotContain is implemented by Archive.ArchiveShouldNotContain.
	sentenceArchiveShouldNotContain = sentence{
		text:        `archive "{string}" should not contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks no file entry of the archive matches a row of the table.",
		example: `archive "app" should not contain:
  | entry   |
  | **/.env |
  | *.pem   |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveShouldNotContain) },
	}
	// sentenceArchiveEntryShouldContain is implemented by Archive.ArchiveEntryShouldContain.
	sentenceArchiveEntryShouldContain = sentence{
		text:        `archive "{string}" entry "{string}" should contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the content of the archive's entry, read up to archive.max_extracted_size, contains the text.",
		example:     `archive "app" entry "VERSION" should contain "1.4.0"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveEntryShouldContain) },
	}
	// sentenceArchiveEntryShouldNotContain is implemented by Archive.ArchiveEntryShouldNotContain.
	sentenceArchiveEntryShouldNotContain = sentence{
		text:        `archive "{string}" entry "{string}" should not contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the content of the archive's entry does not contain the text.",
		example:     `archive "app" entry "config/app.yaml" should not contain "SNAPSHOT"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveEntryShouldNotContain) },
	}
	// sentenceArchiveEntryShouldMatch is implemented by Archive.ArchiveEntryShouldMatch.
	sentenceArchiveEntryShouldMatch = sentence{
		text:        `archive "{string}" entry "{string}" should match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the content of the archive's entry matches the regular expression (Go RE2 syntax).",
		example:     `archive "app" entry "VERSION" should match "^\d+\.\d+\.\d+$"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveEntryShouldMatch) },
	}
	// sentenceArchiveEntryShouldNotMatch is implemented by Archive.ArchiveEntryShouldNotMatch.
	sentenceArchiveEntryShouldNotMatch = sentence{
		text:        `archive "{string}" entry "{string}" should not match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the content of the archive's entry does not match the regular expression (Go RE2 syntax).",
		example:     `archive "app" entry "config/app.yaml" should not match "password: .+"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveEntryShouldNotMatch) },
	}
	// sentenceArchiveEntryIsSaved is implemented by Archive.ArchiveEntryIsSaved.
	sentenceArchiveEntryIsSaved = sentence{
		text:        `archive "{string}" entry "{string}" is saved as "{string}"`,
		keyword:     keywordWhen,
		description: "Saves the content of the archive's entry, which must be UTF-8 text no larger than archive.max_extracted_size, as the value, which later steps read as {{ .Values.<name> }}.",
		example:     `archive "app" entry "VERSION" is saved as "appVersion"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveEntryIsSaved) },
	}
	// sentenceArchiveEntryIsExtracted is implemented by Archive.ArchiveEntryIsExtracted.
	sentenceArchiveEntryIsExtracted = sentence{
		text:        `archive "{string}" entry "{string}" is extracted as "{string}"`,
		keyword:     keywordWhen,
		description: "Extracts the archive's entry as a scenario file named by the alias, which later steps, {{ .Files.<alias> }} and plugins use.",
		example:     `archive "app" entry "bin/app" is extracted as "binary"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ArchiveEntryIsExtracted) },
	}
	// sentenceDownloadedArchiveShouldContain is implemented by Archive.DownloadedArchiveShouldContain.
	sentenceDownloadedArchiveShouldContain = sentence{
		text:        `the file "{url}" downloaded as "{string}" should contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Downloads the URL as the alias, as the download sentence does and reusing an earlier download, then checks the archive as the entries table does.",
		example: `the file "https://downloads.example.com/app/1.4.0/app.zip" downloaded as "app" should contain:
  | entry   | size  |
  | bin/app | 12MiB |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.DownloadedArchiveShouldContain) },
	}
	// sentenceDownloadedArchiveShouldContainExactly is implemented by Archive.DownloadedArchiveShouldContainExactly.
	sentenceDownloadedArchiveShouldContainExactly = sentence{
		text:        `the file "{url}" downloaded as "{string}" should contain exactly {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Downloads the URL as the alias, as the download sentence does, then checks the archive as the exact entries table does.",
		example: `the file "https://downloads.example.com/app/1.4.0/app.zip" downloaded as "app" should contain exactly:
  | entry     |
  | bin/app   |
  | README.md |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.DownloadedArchiveShouldContainExactly) },
	}
)

// The sentences of Artifacts about a workflow's artifacts.
var (
	// sentenceWorkflowArtifactIsDownloaded is implemented by Artifacts.WorkflowArtifactIsDownloaded.
	sentenceWorkflowArtifactIsDownloaded = sentence{
		text:        `the workflow artifact "{string}" is downloaded as "{string}"`,
		keyword:     keywordWhen,
		description: "Waits until the workflow has finished, then downloads its artifact with the name, the newest that has not expired, as a scenario file named by the alias; it is reused afterwards. GitHub only: GitLab keeps artifacts on jobs, and Argo cannot serve them.",
		example:     `the workflow artifact "dist" is downloaded as "dist"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.WorkflowArtifactIsDownloaded) },
	}
	// sentenceWorkflowArtifactIsDownloadedAgain is implemented by Artifacts.WorkflowArtifactIsDownloadedAgain.
	sentenceWorkflowArtifactIsDownloadedAgain = sentence{
		text:        `the workflow artifact "{string}" is downloaded again as "{string}"`,
		keyword:     keywordWhen,
		description: "Downloads the workflow's artifact again, into a new file the alias then names, even when the scenario has downloaded it before. GitHub only.",
		example:     `the workflow artifact "dist" is downloaded again as "dist_again"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.WorkflowArtifactIsDownloadedAgain) },
	}
	// sentenceWorkflowArtifactShouldContain is implemented by Artifacts.WorkflowArtifactShouldContain.
	sentenceWorkflowArtifactShouldContain = sentence{
		text:        `the workflow artifact "{string}" should contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Downloads the workflow's artifact on first use, then checks it, a zip archive, as the entries table of an archive does. GitHub only.",
		example: `the workflow artifact "dist" should contain:
  | entry         |
  | app-linux.zip |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.WorkflowArtifactShouldContain) },
	}
	// sentenceWorkflowArtifactShouldContainExactly is implemented by Artifacts.WorkflowArtifactShouldContainExactly.
	sentenceWorkflowArtifactShouldContainExactly = sentence{
		text:        `the workflow artifact "{string}" should contain exactly {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks the workflow's artifact as its entries table does, and fails when a file entry matches no row. GitHub only.",
		example: `the workflow artifact "dist" should contain exactly:
  | entry           |
  | app-linux.zip   |
  | app-darwin.zip  |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.WorkflowArtifactShouldContainExactly) },
	}
	// sentenceWorkflowArtifactShouldNotContain is implemented by Artifacts.WorkflowArtifactShouldNotContain.
	sentenceWorkflowArtifactShouldNotContain = sentence{
		text:        `the workflow artifact "{string}" should not contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks no file entry of the workflow's artifact matches a row of the table. GitHub only.",
		example: `the workflow artifact "dist" should not contain:
  | entry  |
  | *.tmp  |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.WorkflowArtifactShouldNotContain) },
	}
	// sentenceWorkflowArtifactShouldHaveChecksum is implemented by Artifacts.WorkflowArtifactShouldHaveChecksum.
	sentenceWorkflowArtifactShouldHaveChecksum = sentence{
		text:        `the workflow artifact "{string}" should have the ` + algorithm + ` checksum "{string}"`,
		keyword:     keywordThen,
		description: "Downloads the workflow's artifact on first use, then checks it has the digest, computed with the algorithm; the digest is hex, in any case. GitHub only.",
		example:     `the workflow artifact "dist" should have the sha256 checksum "{{ .Values.distDigest }}"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.WorkflowArtifactShouldHaveChecksum) },
	}
	// sentenceWorkflowArtifactShouldMatchChecksumFile is implemented by Artifacts.WorkflowArtifactShouldMatchChecksumFile.
	sentenceWorkflowArtifactShouldMatchChecksumFile = sentence{
		text:        `the workflow artifact "{string}" should match the checksum file "{string}"`,
		keyword:     keywordThen,
		description: "Downloads the workflow's artifact on first use, then checks it against a checksum file, named by its alias or by a URL, as a scenario file's checksum file check does. GitHub only.",
		example:     `the workflow artifact "dist" should match the checksum file "sums"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.WorkflowArtifactShouldMatchChecksumFile) },
	}
)

// The sentences of Artifacts about a job's artifacts.
var (
	// sentenceJobArtifactIsDownloaded is implemented by Artifacts.JobArtifactIsDownloaded.
	sentenceJobArtifactIsDownloaded = sentence{
		text:        `job "{string}" artifact "{string}" is downloaded as "{string}"`,
		keyword:     keywordWhen,
		description: "Waits until the job has finished, then downloads the file at the path in its artifacts as a scenario file named by the alias; it is reused afterwards. The name must select one job, not several matrix members. GitLab only: GitHub ties artifacts to the workflow, and Argo cannot serve them.",
		example:     `job "build" artifact "dist/app.zip" is downloaded as "app"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactIsDownloaded) },
	}
	// sentenceJobArtifactIsDownloadedAgain is implemented by Artifacts.JobArtifactIsDownloadedAgain.
	sentenceJobArtifactIsDownloadedAgain = sentence{
		text:        `job "{string}" artifact "{string}" is downloaded again as "{string}"`,
		keyword:     keywordWhen,
		description: "Downloads the file of the job's artifacts again, into a new file the alias then names, even when the scenario has downloaded it before. GitLab only.",
		example:     `job "build" artifact "dist/app.zip" is downloaded again as "app_again"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactIsDownloadedAgain) },
	}
	// sentenceJobArtifactsAreDownloaded is implemented by Artifacts.JobArtifactsAreDownloaded.
	sentenceJobArtifactsAreDownloaded = sentence{
		text:        `job "{string}" artifacts are downloaded as "{string}"`,
		keyword:     keywordWhen,
		description: "Waits until the job has finished, then downloads its whole artifacts archive, a zip, as a scenario file named by the alias; it is reused afterwards. The name must select one job, not several matrix members. GitLab only.",
		example:     `job "build" artifacts are downloaded as "build"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactsAreDownloaded) },
	}
	// sentenceJobArtifactsAreDownloadedAgain is implemented by Artifacts.JobArtifactsAreDownloadedAgain.
	sentenceJobArtifactsAreDownloadedAgain = sentence{
		text:        `job "{string}" artifacts are downloaded again as "{string}"`,
		keyword:     keywordWhen,
		description: "Downloads the job's artifacts archive again, into a new file the alias then names, even when the scenario has downloaded it before. GitLab only.",
		example:     `job "build" artifacts are downloaded again as "build_again"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactsAreDownloadedAgain) },
	}
	// sentenceJobArtifactShouldContain is implemented by Artifacts.JobArtifactShouldContain.
	sentenceJobArtifactShouldContain = sentence{
		text:        `job "{string}" artifact "{string}" should contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Downloads the file at the path in the job's artifacts on first use, then checks it, an archive, as the entries table of an archive does; every member of a matrix job is checked. GitLab only.",
		example: `job "build" artifact "dist/app.zip" should contain:
  | entry   |
  | bin/app |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactShouldContain) },
	}
	// sentenceJobArtifactShouldContainExactly is implemented by Artifacts.JobArtifactShouldContainExactly.
	sentenceJobArtifactShouldContainExactly = sentence{
		text:        `job "{string}" artifact "{string}" should contain exactly {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks the file of the job's artifacts as its entries table does, and fails when a file entry matches no row. GitLab only.",
		example: `job "build" artifact "dist/app.zip" should contain exactly:
  | entry     |
  | bin/app   |
  | README.md |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactShouldContainExactly) },
	}
	// sentenceJobArtifactShouldNotContain is implemented by Artifacts.JobArtifactShouldNotContain.
	sentenceJobArtifactShouldNotContain = sentence{
		text:        `job "{string}" artifact "{string}" should not contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks no file entry of the file of the job's artifacts matches a row of the table. GitLab only.",
		example: `job "build" artifact "dist/app.zip" should not contain:
  | entry |
  | *.pem |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactShouldNotContain) },
	}
	// sentenceJobArtifactsShouldContain is implemented by Artifacts.JobArtifactsShouldContain.
	sentenceJobArtifactsShouldContain = sentence{
		text:        `job "{string}" artifacts should contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Downloads the job's artifacts archive on first use, then checks it as the entries table of an archive does; every member of a matrix job is checked. GitLab only.",
		example: `job "build" artifacts should contain:
  | entry        | size |
  | dist/app.zip |      |
  | dist/SUMS    | 1KiB |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactsShouldContain) },
	}
	// sentenceJobArtifactsShouldContainExactly is implemented by Artifacts.JobArtifactsShouldContainExactly.
	sentenceJobArtifactsShouldContainExactly = sentence{
		text:        `job "{string}" artifacts should contain exactly {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks the job's artifacts archive as its entries table does, and fails when a file entry matches no row. GitLab only.",
		example: `job "build" artifacts should contain exactly:
  | entry  |
  | dist/* |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactsShouldContainExactly) },
	}
	// sentenceJobArtifactsShouldNotContain is implemented by Artifacts.JobArtifactsShouldNotContain.
	sentenceJobArtifactsShouldNotContain = sentence{
		text:        `job "{string}" artifacts should not contain {table}`,
		keyword:     keywordThen,
		table:       service.EntriesTable,
		description: "Checks no file entry of the job's artifacts archive matches a row of the table. GitLab only.",
		example: `job "build" artifacts should not contain:
  | entry       |
  | **/*.log    |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactsShouldNotContain) },
	}
	// sentenceJobArtifactShouldHaveChecksum is implemented by Artifacts.JobArtifactShouldHaveChecksum.
	sentenceJobArtifactShouldHaveChecksum = sentence{
		text:        `job "{string}" artifact "{string}" should have the ` + algorithm + ` checksum "{string}"`,
		keyword:     keywordThen,
		description: "Downloads the file at the path in the job's artifacts on first use, then checks it has the digest, computed with the algorithm; the digest is hex, in any case. The name must select one job. GitLab only.",
		example:     `job "build" artifact "dist/app.zip" should have the sha256 checksum "{{ .Values.appDigest }}"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactShouldHaveChecksum) },
	}
	// sentenceJobArtifactShouldMatchChecksumFile is implemented by Artifacts.JobArtifactShouldMatchChecksumFile.
	sentenceJobArtifactShouldMatchChecksumFile = sentence{
		text:        `job "{string}" artifact "{string}" should match the checksum file "{string}"`,
		keyword:     keywordThen,
		description: "Downloads the file at the path in the job's artifacts on first use, then checks it against a checksum file, named by its alias or by a URL, as a scenario file's checksum file check does. GitLab only.",
		example:     `job "build" artifact "dist/app.zip" should match the checksum file "sums"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactShouldMatchChecksumFile) },
	}
	// sentenceJobArtifactShouldMatchChecksumArtifact is implemented by Artifacts.JobArtifactShouldMatchChecksumArtifact.
	sentenceJobArtifactShouldMatchChecksumArtifact = sentence{
		text:        `job "{string}" artifact "{string}" should match the checksum artifact "{string}"`,
		keyword:     keywordThen,
		description: "Checks the file at the path in the job's artifacts against a checksum file at another path of the same job's artifacts, both downloaded on first use. GitLab only.",
		example:     `job "build" artifact "dist/app.zip" should match the checksum artifact "dist/SHA256SUMS"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JobArtifactShouldMatchChecksumArtifact) },
	}
)

// ecosystem is the placeholder of a package registry's ecosystem.
var ecosystem = "{enum:" + strings.Join(ecosystemNames(), ",") + "}"

func ecosystemNames() []string {
	names := make([]string, len(service.PackageEcosystems))
	for i, e := range service.PackageEcosystems {
		names[i] = string(e)
	}
	return names
}

// The sentences of Packages.
var (
	// sentencePackageShouldExist is implemented by Packages.PackageShouldExist.
	sentencePackageShouldExist = sentence{
		text:        `the ` + ecosystem + ` package "{string}" should exist`,
		keyword:     keywordThen,
		description: "Checks the registry has the package at exactly that version: groupId:artifactId[:extension[:classifier]]:version for Maven (extension jar by default; a -SNAPSHOT version is its newest build), name@version for npm, whose version must be semver. While the registry answers not found it waits, up to registries.<ecosystem>.pull_wait; any other error fails at once. The registry is registries.<ecosystem>.server, else Maven Central, or for npm the one ~/.npmrc names, else registry.npmjs.org.",
		example:     `the maven package "org.example:payments-api:1.4.0" should exist`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.PackageShouldExist) },
	}
	// sentenceNoPackageShouldExist is implemented by Packages.PackageShouldNotExist.
	sentenceNoPackageShouldExist = sentence{
		text:        `no ` + ecosystem + ` package "{string}" should exist`,
		keyword:     keywordThen,
		description: "Checks, once, that the registry does not have the package at that version.",
		example:     `no npm package "@example/payments-ui@1.4.0-rc.1" should exist`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.PackageShouldNotExist) },
	}
	// sentencePackageIsDownloaded is implemented by Packages.PackageIsDownloaded.
	sentencePackageIsDownloaded = sentence{
		text:        `the ` + ecosystem + ` package "{string}" is downloaded as "{string}"`,
		keyword:     keywordWhen,
		description: "Waits for the package as the existence check does, then downloads its file (a Maven artifact, an npm tarball) as a scenario file named by the alias, keeping the registry's file name, so the archive and checksum sentences apply to it. The file is verified while it downloads: against Maven's .sha512, .sha256 or .sha1 file, the first the registry has, or npm's dist.integrity. A package the scenario has downloaded is reused, unless its SNAPSHOT has a newer build.",
		example:     `the maven package "org.example:payments-api:jar:1.4.0" is downloaded as "api"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.PackageIsDownloaded) },
	}
)

// The sentences of Files.
var (
	// sentenceFileShouldContain is implemented by Files.FileShouldContain.
	sentenceFileShouldContain = sentence{
		text:        `file "{string}" should contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the content of the scenario file named by the alias contains the text.",
		example:     `file "changelog" should contain "## 1.4.0"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.FileShouldContain) },
	}
	// sentenceFileShouldNotContain is implemented by Files.FileShouldNotContain.
	sentenceFileShouldNotContain = sentence{
		text:        `file "{string}" should not contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the content of the scenario file does not contain the text.",
		example:     `file "changelog" should not contain "SNAPSHOT"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.FileShouldNotContain) },
	}
	// sentenceFileShouldMatch is implemented by Files.FileShouldMatch.
	sentenceFileShouldMatch = sentence{
		text:        `file "{string}" should match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the content of the scenario file matches the regular expression (Go RE2, unanchored).",
		example:     `file "changelog" should match "## \d+\.\d+\.\d+"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.FileShouldMatch) },
	}
	// sentenceFileShouldNotMatch is implemented by Files.FileShouldNotMatch.
	sentenceFileShouldNotMatch = sentence{
		text:        `file "{string}" should not match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the content of the scenario file does not match the regular expression.",
		example:     `file "changelog" should not match "(?i)todo"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.FileShouldNotMatch) },
	}
)

// The sentences of Images.
var (
	// sentenceImageShouldExist is implemented by Images.ImageShouldExist.
	sentenceImageShouldExist = sentence{
		text:        `the image "{string}" should exist`,
		keyword:     keywordThen,
		description: "Checks the registry has the image, a reference with a tag or a digest (an image with neither is refused: there is no implicit latest). Only the registry is asked, with the host's credentials (Docker's config.json and credential helpers, Podman's auth.json); no daemon is needed. While the registry answers not found it waits, up to registries.container.pull_wait.",
		example:     `the image "registry.example.com/payments-api:1.4.0" should exist`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ImageShouldExist) },
	}
	// sentenceNoImageShouldExist is implemented by Images.ImageShouldNotExist.
	sentenceNoImageShouldExist = sentence{
		text:        `no image "{string}" should exist`,
		keyword:     keywordThen,
		description: "Checks, once, that the registry does not have the image.",
		example:     `no image "registry.example.com/payments-api:1.4.0-rc.1" should exist`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ImageShouldNotExist) },
	}
	// sentenceImageShouldHaveLabels is implemented by Images.ImageShouldHaveLabels.
	sentenceImageShouldHaveLabels = sentence{
		text:        `the image "{string}" should have the labels {table}`,
		keyword:     keywordThen,
		table:       service.LabelsTable,
		description: "Checks the image's config has each label of the table with its value, for the platform registries.container.platform names (the host's linux architecture by default). The label column is required.",
		example: `the image "registry.example.com/payments-api:1.4.0" should have the labels:
  | label                            | value |
  | org.opencontainers.image.version | 1.4.0 |`,
		bind: func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ImageShouldHaveLabels) },
	}
	// sentenceImageShouldBeImage is implemented by Images.ImageShouldBeImage.
	sentenceImageShouldBeImage = sentence{
		text:        `the image "{string}" should be the image "{string}"`,
		keyword:     keywordThen,
		description: "Checks both references have the same digest as published, an index's for a multi-arch tag: a tag that points at the same image as another.",
		example:     `the image "registry.example.com/payments-api:latest" should be the image "registry.example.com/payments-api:1.4.0"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ImageShouldBeImage) },
	}
	// sentenceImageDigestIsSaved is implemented by Images.ImageDigestIsSaved.
	sentenceImageDigestIsSaved = sentence{
		text:        `the image "{string}" digest is saved as "{string}"`,
		keyword:     keywordWhen,
		description: "Saves the image's digest as published (sha256:…), an index's for a multi-arch tag, as the value, which later steps read as {{ .Values.<name> }}.",
		example:     `the image "registry.example.com/payments-api:1.4.0" digest is saved as "apiDigest"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ImageDigestIsSaved) },
	}
)

// The sentences of Runs.
var (
	// sentenceFileIsRun is implemented by Runs.FileIsRun.
	sentenceFileIsRun = sentence{
		text:        `file "{string}" is run`,
		keyword:     keywordWhen,
		description: "Runs the scenario file named by the alias as a program, made executable, in a new empty folder, with stdin closed and only PATH, HOME, TMPDIR, LANG, LC_ALL and execution.commands.environment from the host's environment. Its exit code, output and error output become the last result; it fails only when it cannot start, an output exceeds execution.commands.max_output or the scenario ends.",
		example:     `file "cli" is run`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(withoutArguments(s.Tools.FileIsRun)) },
	}
	// sentenceFileIsRunWithArguments is implemented by Runs.FileIsRun.
	sentenceFileIsRunWithArguments = sentence{
		text:        `file "{string}" is run with the arguments ["{[]string}"]`,
		keyword:     keywordWhen,
		description: "Runs the scenario file as the sentence without arguments does, with the arguments, each quoted, between brackets.",
		example:     `file "cli" is run with the arguments ["--version"]`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.FileIsRun) },
	}
	// sentenceJarIsRun is implemented by Runs.JarIsRun.
	sentenceJarIsRun = sentence{
		text:        `jar "{string}" is run`,
		keyword:     keywordWhen,
		description: "Runs the scenario file named by the alias with java -jar, as a file is run: $JAVA_HOME/bin/java when execution.commands.environment passes JAVA_HOME, else java on PATH; a missing java fails, naming it.",
		example:     `jar "api" is run`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(withoutArguments(s.Tools.JarIsRun)) },
	}
	// sentenceJarIsRunWithArguments is implemented by Runs.JarIsRun.
	sentenceJarIsRunWithArguments = sentence{
		text:        `jar "{string}" is run with the arguments ["{[]string}"]`,
		keyword:     keywordWhen,
		description: "Runs the jar as the sentence without arguments does, with the arguments, each quoted, between brackets.",
		example:     `jar "api" is run with the arguments ["--spring.main.web-application-type=none", "--version"]`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.JarIsRun) },
	}
	// sentenceExitCodeShouldBe is implemented by Runs.ExitCodeShouldBe.
	sentenceExitCodeShouldBe = sentence{
		text:        `the exit code should be {int}`,
		keyword:     keywordThen,
		description: "Checks the exit code of the last run, a file's, a jar's or a container's. It fails when nothing has run yet.",
		example:     "the exit code should be 0",
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ExitCodeShouldBe) },
	}
	// sentenceOutputShouldContain is implemented by Runs.OutputShouldContain.
	sentenceOutputShouldContain = sentence{
		text:        `the output should contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the standard output of the last run contains the text.",
		example:     `the output should contain "1.4.0"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.OutputShouldContain) },
	}
	// sentenceOutputShouldNotContain is implemented by Runs.OutputShouldNotContain.
	sentenceOutputShouldNotContain = sentence{
		text:        `the output should not contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the standard output of the last run does not contain the text.",
		example:     `the output should not contain "ERROR"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.OutputShouldNotContain) },
	}
	// sentenceOutputShouldMatch is implemented by Runs.OutputShouldMatch.
	sentenceOutputShouldMatch = sentence{
		text:        `the output should match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the standard output of the last run matches the regular expression (Go RE2, unanchored).",
		example:     `the output should match "v?\d+\.\d+\.\d+"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.OutputShouldMatch) },
	}
	// sentenceOutputShouldNotMatch is implemented by Runs.OutputShouldNotMatch.
	sentenceOutputShouldNotMatch = sentence{
		text:        `the output should not match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the standard output of the last run does not match the regular expression.",
		example:     `the output should not match "(?i)exception"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.OutputShouldNotMatch) },
	}
	// sentenceErrorOutputShouldContain is implemented by Runs.ErrorOutputShouldContain.
	sentenceErrorOutputShouldContain = sentence{
		text:        `the error output should contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the standard error of the last run contains the text.",
		example:     `the error output should contain "deprecated"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ErrorOutputShouldContain) },
	}
	// sentenceErrorOutputShouldNotContain is implemented by Runs.ErrorOutputShouldNotContain.
	sentenceErrorOutputShouldNotContain = sentence{
		text:        `the error output should not contain "{string}"`,
		keyword:     keywordThen,
		description: "Checks the standard error of the last run does not contain the text.",
		example:     `the error output should not contain "panic:"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ErrorOutputShouldNotContain) },
	}
	// sentenceErrorOutputShouldMatch is implemented by Runs.ErrorOutputShouldMatch.
	sentenceErrorOutputShouldMatch = sentence{
		text:        `the error output should match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the standard error of the last run matches the regular expression (Go RE2, unanchored).",
		example:     `the error output should match "WARN\s+\w+"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ErrorOutputShouldMatch) },
	}
	// sentenceErrorOutputShouldNotMatch is implemented by Runs.ErrorOutputShouldNotMatch.
	sentenceErrorOutputShouldNotMatch = sentence{
		text:        `the error output should not match "{regexp}"`,
		keyword:     keywordThen,
		description: "Checks the standard error of the last run does not match the regular expression.",
		example:     `the error output should not match "(?i)error"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ErrorOutputShouldNotMatch) },
	}
)

// The sentences of Containers.
var (
	// sentenceContainerIsRun is implemented by Containers.ContainerIsRun.
	sentenceContainerIsRun = sentence{
		text:        `container "{string}" is run from the image "{string}"`,
		keyword:     keywordWhen,
		description: "Runs a container of the image to completion with registries.container.provider (docker or podman), pulling the image first and removing the container after; it gets none of the host's environment. Its exit code, output and error output become the last result.",
		example:     `container "migrate" is run from the image "registry.example.com/payments-migrations:1.4.0"`,
		bind: func(s Scope) runtime.Invoker {
			return runtime.Method(withoutContainerArguments(s.Tools.ContainerIsRun))
		},
	}
	// sentenceContainerIsRunWithArguments is implemented by Containers.ContainerIsRun.
	sentenceContainerIsRunWithArguments = sentence{
		text:        `container "{string}" is run from the image "{string}" with the arguments ["{[]string}"]`,
		keyword:     keywordWhen,
		description: "Runs a container of the image as the sentence without arguments does, passing the arguments, each quoted, between brackets, to its entrypoint.",
		example:     `container "migrate" is run from the image "registry.example.com/payments-migrations:1.4.0" with the arguments ["--dry-run"]`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ContainerIsRun) },
	}
	// sentenceContainerIsStarted is implemented by Containers.ContainerIsStarted.
	sentenceContainerIsStarted = sentence{
		text:        `container "{string}" is started from the image "{string}"`,
		keyword:     keywordWhen,
		description: "Starts a container of the image in the background, pulling the image first, named by the alias within the scenario; it gets none of the host's environment and is removed, with its volumes, when the scenario ends.",
		example:     `container "db" is started from the image "postgres:16"`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ContainerIsStarted) },
	}
	// sentenceContainerRuns is implemented by Containers.ContainerRuns.
	sentenceContainerRuns = sentence{
		text:        `container "{string}" runs ["{[]string}"]`,
		keyword:     keywordWhen,
		description: "Runs the command, each word quoted, between brackets, inside a container the scenario started, named by its alias; an alias the scenario has not started fails, naming it. Its exit code, output and error output become the last result.",
		example:     `container "db" runs ["pg_isready", "-U", "postgres"]`,
		bind:        func(s Scope) runtime.Invoker { return runtime.Method(s.Tools.ContainerRuns) },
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
	sentenceFileIsDownloaded,
	sentenceFileIsDownloadedWithHeaders,
	sentenceFileIsDownloadedAgain,
	sentenceFileIsDownloadedAgainWithHeaders,
	sentenceFileShouldHaveChecksum,
	sentenceFileShouldMatchChecksumFile,
	sentenceChecksumIsSaved,
	sentenceArchiveShouldContainEntry,
	sentenceArchiveShouldNotContainEntry,
	sentenceArchiveShouldContain,
	sentenceArchiveShouldContainExactly,
	sentenceArchiveShouldNotContain,
	sentenceArchiveEntryShouldContain,
	sentenceArchiveEntryShouldNotContain,
	sentenceArchiveEntryShouldMatch,
	sentenceArchiveEntryShouldNotMatch,
	sentenceArchiveEntryIsSaved,
	sentenceArchiveEntryIsExtracted,
	sentenceDownloadedArchiveShouldContain,
	sentenceDownloadedArchiveShouldContainExactly,
	sentenceWorkflowArtifactIsDownloaded,
	sentenceWorkflowArtifactIsDownloadedAgain,
	sentenceWorkflowArtifactShouldContain,
	sentenceWorkflowArtifactShouldContainExactly,
	sentenceWorkflowArtifactShouldNotContain,
	sentenceWorkflowArtifactShouldHaveChecksum,
	sentenceWorkflowArtifactShouldMatchChecksumFile,
	sentenceJobArtifactIsDownloaded,
	sentenceJobArtifactIsDownloadedAgain,
	sentenceJobArtifactsAreDownloaded,
	sentenceJobArtifactsAreDownloadedAgain,
	sentenceJobArtifactShouldContain,
	sentenceJobArtifactShouldContainExactly,
	sentenceJobArtifactShouldNotContain,
	sentenceJobArtifactsShouldContain,
	sentenceJobArtifactsShouldContainExactly,
	sentenceJobArtifactsShouldNotContain,
	sentenceJobArtifactShouldHaveChecksum,
	sentenceJobArtifactShouldMatchChecksumFile,
	sentenceJobArtifactShouldMatchChecksumArtifact,
	sentencePackageShouldExist,
	sentenceNoPackageShouldExist,
	sentencePackageIsDownloaded,
	sentenceFileShouldContain,
	sentenceFileShouldNotContain,
	sentenceFileShouldMatch,
	sentenceFileShouldNotMatch,
	sentenceImageShouldExist,
	sentenceNoImageShouldExist,
	sentenceImageShouldHaveLabels,
	sentenceImageShouldBeImage,
	sentenceImageDigestIsSaved,
	sentenceFileIsRun,
	sentenceFileIsRunWithArguments,
	sentenceJarIsRun,
	sentenceJarIsRunWithArguments,
	sentenceExitCodeShouldBe,
	sentenceOutputShouldContain,
	sentenceOutputShouldNotContain,
	sentenceOutputShouldMatch,
	sentenceOutputShouldNotMatch,
	sentenceErrorOutputShouldContain,
	sentenceErrorOutputShouldNotContain,
	sentenceErrorOutputShouldMatch,
	sentenceErrorOutputShouldNotMatch,
	sentenceContainerIsRun,
	sentenceContainerIsRunWithArguments,
	sentenceContainerIsStarted,
	sentenceContainerRuns,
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
	return map[string]string{"start": "enum:" + strings.Join(modes, ","), "status": "status", "entry": "glob", "size": "size"}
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

// withoutHeaders binds the form of a download whose sentence has no headers table.
func withoutHeaders(download func(context.Context, string, string, []service.Header) (context.Context, error)) func(context.Context, string, string) (context.Context, error) {
	return func(ctx context.Context, url, alias string) (context.Context, error) {
		return download(ctx, url, alias, nil)
	}
}

// withoutArguments binds the form of a run whose sentence has no arguments.
func withoutArguments(run func(context.Context, string, []string) (context.Context, error)) func(context.Context, string) (context.Context, error) {
	return func(ctx context.Context, file string) (context.Context, error) {
		return run(ctx, file, nil)
	}
}

// withoutContainerArguments binds the form of a container run whose sentence has no
// arguments.
func withoutContainerArguments(run func(context.Context, string, string, []string) (context.Context, error)) func(context.Context, string, string) (context.Context, error) {
	return func(ctx context.Context, alias, image string) (context.Context, error) {
		return run(ctx, alias, image, nil)
	}
}

// userTriggersJob binds the form of a trigger with no variables table.
func userTriggersJob(e service.Engine) func(context.Context, string) (context.Context, error) {
	return func(ctx context.Context, job string) (context.Context, error) {
		return e.UserTriggersJob(ctx, job, nil)
	}
}
