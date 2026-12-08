package integration

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

var (
	sentenceUsingWorkflow = sentence{
		text:        `using workflow "{glob}"`,
		keyword:     keywordGiven,
		description: "Selects the workflow by a glob over its name (a GitLab pipeline name, a GitHub Actions workflow name, an Argo workflow template): the one a start starts and the run the expectations check. Sauron never picks one when several match; an empty glob selects every run.",
		example:     `using workflow "release-*"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.UsingWorkflow) },
	}

	sentenceWorkflowIsStartedOnBranch = sentence{
		text:        `the workflow is started on the branch`,
		keyword:     keywordWhen,
		description: "Starts the workflow on the branch the scenario works on, or on the repository's default branch when it names none (Argo needs a named branch). A new branch must have been created by a commit or a merge request first; a run still going after the scenario is canceled.",
		example:     "the workflow is started on the branch",
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(withoutTrailingArg(s.Driver.WorkflowIsStartedOnBranch))
		},
	}
	sentenceWorkflowIsStartedOnBranchWithVariables = sentence{
		text:        `the workflow is started on the branch with the variables {table}`,
		keyword:     keywordWhen,
		table:       service.VariablesTable,
		description: "Starts the workflow on the branch, as the sentence without variables does, passing each row of the table: as inputs on GitHub, pipeline variables on GitLab, template parameters on Argo. The name column is required.",
		example: `the workflow is started on the branch with the variables:
  | name        | value   |
  | ENVIRONMENT | staging |
  | DRY_RUN     | true    |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.WorkflowIsStartedOnBranch) },
	}

	sentenceWorkflowIsStartedOnCommit = sentence{
		text:        `the workflow is started on the commit`,
		keyword:     keywordWhen,
		description: "Starts the workflow on the commit the scenario made. GitLab and GitHub start it on the commit's branch and fail if the branch has moved past the commit; Argo receives the commit's SHA.",
		example:     "the workflow is started on the commit",
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(withoutTrailingArg(s.Driver.WorkflowIsStartedOnCommit))
		},
	}
	sentenceWorkflowIsStartedOnCommitWithVariables = sentence{
		text:        `the workflow is started on the commit with the variables {table}`,
		keyword:     keywordWhen,
		table:       service.VariablesTable,
		description: "Starts the workflow on the commit, as the sentence without variables does, passing each row of the table: as inputs on GitHub, pipeline variables on GitLab, template parameters on Argo. The name column is required.",
		example: `the workflow is started on the commit with the variables:
  | name        | value   |
  | ENVIRONMENT | staging |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.WorkflowIsStartedOnCommit) },
	}

	sentenceUserTriggersJob = sentence{
		text:        `a user triggers job "{string}"`,
		keyword:     keywordWhen,
		description: "Starts a job that waits for a person: GitLab plays the manual job, GitHub approves its deployment, Argo resumes the suspended step. It waits until the job is WAITING, and fails at once if the job reaches a final status first.",
		example:     `a user triggers job "deploy-production"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(withoutTrailingArgAfter1(s.Driver.UserTriggersJob))
		},
	}
	sentenceUserTriggersJobWithVariables = sentence{
		text:        `a user triggers job "{string}" with the variables {table}`,
		keyword:     keywordWhen,
		table:       service.VariablesTable,
		description: "Starts a job that waits for a person, as the sentence without variables does, passing each row of the table: as job variables on GitLab, the suspended step's outputs on Argo. GitHub approvals take no variables, so it fails there.",
		example: `a user triggers job "deploy-production" with the variables:
  | name    | value |
  | VERSION | 1.4.0 |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.UserTriggersJob) },
	}

	sentenceWorkflowStatusShouldBe = sentence{
		text:        `the workflow status should be {status}`,
		keyword:     keywordThen,
		description: "Waits until the workflow has the status, up to the scenario timeout. It fails at once when the workflow ends with another status, or stops at WAITING for a person when another status is expected.",
		example:     "the workflow status should be SUCCEEDED",
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.WorkflowStatusShouldBe) },
	}
	sentenceWorkflowShouldTakeAtMost = sentence{
		text:        `the workflow should take at most {duration}`,
		keyword:     keywordThen,
		description: "Waits until the workflow has finished, then checks it took no longer than the duration.",
		example:     "the workflow should take at most 15m",
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.WorkflowShouldTakeAtMost) },
	}
	sentenceWorkflowShouldTakeAtLeast = sentence{
		text:        `the workflow should take at least {duration}`,
		keyword:     keywordThen,
		description: "Waits until the workflow has finished, then checks it took at least the duration.",
		example:     "the workflow should take at least 30s",
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.WorkflowShouldTakeAtLeast) },
	}
	sentenceWorkflowShouldHaveAnArtifact = sentence{
		text:        `the workflow should have an artifact "{string}"`,
		keyword:     keywordThen,
		description: "Waits until the workflow has finished, then checks it has an artifact with the name (on Argo, a global output, which needs an artifact repository). GitLab keeps artifacts on jobs, so it fails there.",
		example:     `the workflow should have an artifact "test-report"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(func(ctx context.Context, artifact string) error {
				return s.Driver.WorkflowShouldHaveTheArtifacts(ctx, []string{artifact})
			})
		},
	}
	sentenceWorkflowShouldHaveTheArtifacts = sentence{
		text:        `the workflow should have the artifacts {table}`,
		keyword:     keywordThen,
		table:       service.ArtifactsTable,
		description: "Waits until the workflow has finished, then checks it has every artifact of the table's artifact column. GitLab keeps artifacts on jobs, so it fails there.",
		example: `the workflow should have the artifacts:
  | artifact      |
  | test-report   |
  | coverage-html |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.WorkflowShouldHaveTheArtifacts) },
	}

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
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.JobsShouldBe) },
	}
	sentenceJobsShouldBeExactly = sentence{
		text:        `the jobs should be exactly {table}`,
		keyword:     keywordThen,
		table:       service.JobsTable,
		description: "Checks the jobs as the jobs table does, and fails when the workflow has a job no row names.",
		example: `the jobs should be exactly:
  | name  | status    |
  | lint  | SUCCEEDED |
  | build | SUCCEEDED |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.JobsShouldBeExactly) },
	}

	sentenceJobShouldExist = sentence{
		text:        `job "{string}" should exist`,
		keyword:     keywordThen,
		description: "Waits until the workflow has a job with the name. A matrix job's name covers every member; \"unit-test[linux, 18]\" names one.",
		example:     `job "unit-test" should exist`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.JobShouldExist) },
	}
	sentenceNoJobShouldExist = sentence{
		text:        `no job "{string}" should exist`,
		keyword:     keywordThen,
		description: "Waits for the workflow, then checks once that it has no job with the name, since the engine creates a workflow's jobs with it.",
		example:     `no job "deploy-production" should exist`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.NoJobShouldExist) },
	}
	sentenceJobStatusShouldBe = sentence{
		text:        `job "{string}" status should be {status}`,
		keyword:     keywordThen,
		description: "Waits until the job has the status, failing at once when it ends with another or stops at WAITING for a person. Every member of a matrix job must reach it; \"unit-test[linux, 18]\" names one member.",
		example:     `job "unit-test" status should be SUCCEEDED`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.JobStatusShouldBe) },
	}
	sentenceJobShouldTakeAtMost = sentence{
		text:        `job "{string}" should take at most {duration}`,
		keyword:     keywordThen,
		description: "Waits until the job, every member of a matrix job, has finished, then checks it took no longer than the duration.",
		example:     `job "build" should take at most 5m`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.JobShouldTakeAtMost) },
	}
	sentenceJobShouldTakeAtLeast = sentence{
		text:        `job "{string}" should take at least {duration}`,
		keyword:     keywordThen,
		description: "Waits until the job, every member of a matrix job, has finished, then checks it took at least the duration.",
		example:     `job "integration-test" should take at least 1m`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.JobShouldTakeAtLeast) },
	}
	sentenceJobLogShouldContain = sentence{
		text:        `job "{string}" log should contain "{string}"`,
		keyword:     keywordThen,
		description: "Waits for the job to finish, then holds if its log contains the text.",
		example:     `job "publish" log should contain "Published 1.4.0"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.JobLogShouldContain) },
	}
	sentenceJobLogShouldNotContain = sentence{
		text:        `job "{string}" log should not contain "{string}"`,
		keyword:     keywordThen,
		description: "Waits for the job to finish, then holds if its log does not contain the text.",
		example:     `job "unit-test" log should not contain "FAIL"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.JobLogShouldNotContain) },
	}
	sentenceJobLogShouldMatch = sentence{
		text:        `job "{string}" log should match "{regexp}"`,
		keyword:     keywordThen,
		description: "Waits for the job to finish, then holds if its log matches the regular expression (Go RE2 syntax).",
		example:     `job "unit-test" log should match "coverage: \d+\.\d+% of statements"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.JobLogShouldMatch) },
	}
	sentenceJobLogShouldNotMatch = sentence{
		text:        `job "{string}" log should not match "{regexp}"`,
		keyword:     keywordThen,
		description: "Waits for the job to finish, then holds if its log does not match the regular expression (Go RE2 syntax).",
		example:     `job "unit-test" log should not match "panic: .+"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.JobLogShouldNotMatch) },
	}
	sentenceJobShouldHaveAnArtifact = sentence{
		text:        `job "{string}" should have an artifact "{string}"`,
		keyword:     keywordThen,
		description: "Waits until the job has finished, then checks it has the artifact: a file path among its artifacts on GitLab, an output artifact on Argo. GitHub ties artifacts to the workflow, so it fails there.",
		example:     `job "build" should have an artifact "dist/app.tar.gz"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(func(ctx context.Context, job, artifact string) error {
				return s.Driver.JobShouldHaveTheArtifacts(ctx, job, []string{artifact})
			})
		},
	}
	sentenceJobShouldHaveTheArtifacts = sentence{
		text:        `job "{string}" should have the artifacts {table}`,
		keyword:     keywordThen,
		table:       service.ArtifactsTable,
		description: "Waits until the job has finished, then checks it has every artifact of the table's artifact column. GitHub ties artifacts to the workflow, so it fails there.",
		example: `job "build" should have the artifacts:
  | artifact        |
  | dist/app.tar.gz |
  | dist/checksums  |`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.JobShouldHaveTheArtifacts) },
	}
)

var (
	sentenceProjectHasVariables = sentence{
		text:        `the project has the variables {table}`,
		keyword:     keywordGiven,
		table:       service.VariablesTable,
		description: "Sets each row as a plain variable of the project's CI, before the push or merge request that starts the pipeline: a CI/CD variable of GitLab, neither masked, protected nor scoped, or a repository variable of GitHub Actions (vars.<name>). Every run of the project reads it while the scenario lasts; after the scenario it is deleted, or its old value is put back. Never a secret: the value shows in the project's settings, the job logs and the report. A masked, hidden, file or environment-scoped GitLab variable of that name fails the step, changing nothing. Name the project first; Git engines only, the repository's own CI.",
		example: `the project has the variables:
  | name          | value   |
  | DEPLOY_TARGET | staging |
  | FEATURE_FLAGS | beta    |`,
		needsGitEngine: true,
		bind:           func(s ScenarioScope) runtime.Invoker { return runtime.Method(gitEngine(s).ProjectHasVariables) },
	}
	sentenceWorkflowIsStartedOnMergeRequest = sentence{
		text:                     `the workflow is started on the merge request`,
		keyword:                  keywordWhen,
		description:              "Starts a merge request pipeline for the scenario's merge request, opened or named before. GitLab's own CI only; GitHub cannot start a run on a pull request, so push a commit to it instead.",
		example:                  "the workflow is started on the merge request",
		needsGitEngine:           true,
		needsMergeRequestStarter: true,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(mergeRequestStarter(s).WorkflowIsStartedOnMergeRequest)
		},
	}
	sentenceWorkflowShouldBeTriggered = sentence{
		text:           `a workflow should be triggered`,
		keyword:        keywordThen,
		description:    "Waits until the engine has started a workflow on the scenario's last Git event, a push or a merge request, up to the scenario timeout. Git engines only, the repository's own CI.",
		example:        "a workflow should be triggered",
		needsGitEngine: true,
		bind:           func(s ScenarioScope) runtime.Invoker { return runtime.Method(gitEngine(s).WorkflowShouldBeTriggered) },
	}
	sentenceNoWorkflowShouldBeTriggered = sentence{
		text:           `no workflow should be triggered`,
		keyword:        keywordThen,
		description:    "Holds when no workflow appears on the scenario's last Git event before the scenario timeout, so it waits out the remaining time; it fails as soon as one appears. Git engines only, the repository's own CI.",
		example:        "no workflow should be triggered",
		needsGitEngine: true,
		bind:           func(s ScenarioScope) runtime.Invoker { return runtime.Method(gitEngine(s).NoWorkflowShouldBeTriggered) },
	}
)
