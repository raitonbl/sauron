package integration

import (
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

var (
	sentenceProject = sentence{
		text:        `the project "{string}"`,
		keyword:     keywordGiven,
		description: "Names the project on the Git host the scenario works on: a GitLab project path or a GitHub owner/repository. Every other repository sentence needs it first.",
		example:     `the project "platform/payments-api"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.Project) },
	}
	sentenceMergeRequestIsOpen = sentence{
		text:        `the merge request {int} is open`,
		keyword:     keywordGiven,
		description: "Works on an existing merge request, which must be open; its source branch becomes the branch the scenario works on, so no branch sentence may be used with it. Sauron never closes it.",
		example:     "the merge request 128 is open",
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.MergeRequestIsOpen) },
	}
	sentenceBranch = sentence{
		text:        `the branch "{string}"`,
		keyword:     keywordGiven,
		description: "Works on an existing branch, in place: the scenario's commit stays in its history and the branch is never deleted. Fails if the branch does not exist.",
		example:     `the branch "develop"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.Branch) },
	}
	sentenceNewBranch = sentence{
		text:        `a new branch "{string}" based on "{string}"`,
		keyword:     keywordGiven,
		description: "Works on a new branch from the base, created only by the scenario's commit or merge request; until then files are read from the base. The branch must not exist yet, and it is always deleted after the scenario.",
		example:     `a new branch "feature/sauron-login" based on "main"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.NewBranch) },
	}
	sentenceNewBranchMatching = sentence{
		text:        `a new branch matching "{glob}" based on "{string}"`,
		keyword:     keywordGiven,
		description: "Works on a new branch from the base, named from the glob: each * becomes random letters and digits and each ? one, so runs never collide. Like any new branch, the scenario's commit or merge request creates it, and it is always deleted after the scenario.",
		example:     `a new branch matching "sauron/*" based on "main"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.NewBranchMatching) },
	}

	sentenceFileIsStagedWith = sentence{
		text:        `the file "{string}" is staged with {docstring}`,
		keyword:     keywordGiven,
		description: "Stages the doc string as the whole content of the file, created if it does not exist, for the scenario's one commit. Name the branch or the merge request first; staging the same file again replaces that change.",
		example: `the file "config/app.yaml" is staged with:
  """yaml
  replicas: 2
  logLevel: debug
  """`,
		bind: func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.FileIsStagedWith) },
	}
	sentenceNpmPackageVersionIsStagedAs = sentence{
		text:        `the npm package version is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the version of the root package.json and stages the file for the scenario's one commit, leaving the rest unchanged. The package-lock.json or npm-shrinkwrap.json beside it, when present, gets the same version and is staged with it. The file must exist on the branch, which must be named first.",
		example:     `the npm package version is staged as "1.4.0"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(rootVersionIsStaged(s.Driver, service.ManifestEcosystemNPM))
		},
	}
	sentenceNpmPackageVersionInIsStagedAs = sentence{
		text:        `the npm package version in "{string}" is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the version of the package.json at the path and stages the file for the scenario's one commit, leaving the rest unchanged. The package-lock.json or npm-shrinkwrap.json beside it, when present, gets the same version and is staged with it. The file must exist on the branch, which must be named first.",
		example:     `the npm package version in "packages/web/package.json" is staged as "1.4.0"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(versionAtPathIsStaged(s.Driver, service.ManifestEcosystemNPM))
		},
	}
	sentenceMavenProjectVersionIsStagedAs = sentence{
		text:        `the maven project version is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the project version of the root pom.xml and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the maven project version is staged as "2.1.0-SNAPSHOT"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(rootVersionIsStaged(s.Driver, service.ManifestEcosystemMaven))
		},
	}
	sentenceMavenProjectVersionInIsStagedAs = sentence{
		text:        `the maven project version in "{string}" is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the project version of the pom.xml at the path and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the maven project version in "services/billing/pom.xml" is staged as "2.1.0"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(versionAtPathIsStaged(s.Driver, service.ManifestEcosystemMaven))
		},
	}
	sentenceGoVersionIsStagedAs = sentence{
		text:        `the go version is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the go directive of the root go.mod and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the go version is staged as "1.24"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(rootVersionIsStaged(s.Driver, service.ManifestEcosystemGo))
		},
	}
	sentenceGoVersionInIsStagedAs = sentence{
		text:        `the go version in "{string}" is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the go directive of the go.mod at the path and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the go version in "tools/go.mod" is staged as "1.24"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(versionAtPathIsStaged(s.Driver, service.ManifestEcosystemGo))
		},
	}
	sentenceGoToolchainIsStagedAs = sentence{
		text:        `the go toolchain is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the toolchain directive of the root go.mod and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the go toolchain is staged as "go1.24.2"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(rootVersionIsStaged(s.Driver, service.ManifestEcosystemGoToolchain))
		},
	}
	sentenceGoToolchainInIsStagedAs = sentence{
		text:        `the go toolchain in "{string}" is staged as "{string}"`,
		keyword:     keywordGiven,
		description: "Sets the toolchain directive of the go.mod at the path and stages the file for the scenario's one commit, leaving the rest unchanged. The file must exist on the branch, which must be named first.",
		example:     `the go toolchain in "tools/go.mod" is staged as "go1.24.2"`,
		bind: func(s ScenarioScope) runtime.Invoker {
			return runtime.Method(versionAtPathIsStaged(s.Driver, service.ManifestEcosystemGoToolchain))
		},
	}

	sentenceCommitIsPushed = sentence{
		text:        `a commit is pushed`,
		keyword:     keywordWhen,
		description: "Makes the scenario's one commit of everything staged and pushes it to the branch the scenario works on, creating a new branch first; at least one change must be staged. On a merge request's source branch the Git event is a merge request event, otherwise a push.",
		example:     "a commit is pushed",
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.CommitIsPushed) },
	}

	sentenceMergeRequestIsOpenedInto = sentence{
		text:        `a merge request is opened into "{string}"`,
		keyword:     keywordWhen,
		description: "Opens a merge request (a pull request on GitHub) from the branch the scenario works on into the target, committing any staged changes first; a new branch needs some. It is closed after the scenario unless execution.post_execution_cleanup.enabled is false.",
		example:     `a merge request is opened into "main"`,
		bind:        func(s ScenarioScope) runtime.Invoker { return runtime.Method(s.Driver.MergeRequestIsOpenedInto) },
	}
)
