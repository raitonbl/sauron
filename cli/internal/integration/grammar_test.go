package integration

import (
	"reflect"
	"regexp"
	"testing"

	"github.com/cucumber/godog"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	typeOfRepository       = reflect.TypeFor[workflow.Repository]()
	typeOfEngine           = reflect.TypeFor[workflow.Engine]()
	typeOfNegatedEngine    = reflect.TypeFor[workflow.NegatedEngine]()
	typeOfGitEngine        = reflect.TypeFor[workflow.GitEngine]()
	typeOfNegatedGitEngine = reflect.TypeFor[workflow.NegatedGitEngine]()
	typeOfTable            = reflect.TypeFor[*godog.Table]()
	typeOfDocString        = reflect.TypeFor[*godog.DocString]()
)

// sentenceCases pairs every sentence with the method that implements it.
var sentenceCases = []struct {
	sentence Sentence
	api      reflect.Type
	method   string
}{
	{SentenceProject, typeOfRepository, "Project"},
	{SentenceMergeRequestIsOpen, typeOfRepository, "MergeRequestIsOpen"},
	{SentenceBranch, typeOfRepository, "Branch"},
	{SentenceNewBranch, typeOfRepository, "NewBranch"},
	{SentenceNewBranchMatching, typeOfRepository, "NewBranchMatching"},
	{SentenceFileIsStagedWith, typeOfRepository, "FileIsStagedWith"},
	{SentenceNpmPackageVersionIsStagedAs, typeOfRepository, "NpmPackageVersionIsStagedAs"},
	{SentenceNpmPackageVersionInIsStagedAs, typeOfRepository, "NpmPackageVersionInIsStagedAs"},
	{SentenceMavenProjectVersionIsStagedAs, typeOfRepository, "MavenProjectVersionIsStagedAs"},
	{SentenceMavenProjectVersionInIsStagedAs, typeOfRepository, "MavenProjectVersionInIsStagedAs"},
	{SentenceGoVersionIsStagedAs, typeOfRepository, "GoVersionIsStagedAs"},
	{SentenceGoVersionInIsStagedAs, typeOfRepository, "GoVersionInIsStagedAs"},
	{SentenceGoToolchainIsStagedAs, typeOfRepository, "GoToolchainIsStagedAs"},
	{SentenceGoToolchainInIsStagedAs, typeOfRepository, "GoToolchainInIsStagedAs"},
	{SentenceCommitIsPushed, typeOfRepository, "CommitIsPushed"},
	{SentenceCommitIsPushedWithParameters, typeOfRepository, "CommitIsPushed"},
	{SentenceMergeRequestIsOpenedInto, typeOfRepository, "MergeRequestIsOpenedInto"},
	{SentenceMergeRequestIsOpenedIntoWithParameters, typeOfRepository, "MergeRequestIsOpenedInto"},
	{SentenceUsingWorkflow, typeOfEngine, "UsingWorkflow"},
	{SentenceWorkflowIsStartedOnBranch, typeOfEngine, "WorkflowIsStartedOnBranch"},
	{SentenceWorkflowIsStartedOnBranchWithParameters, typeOfEngine, "WorkflowIsStartedOnBranch"},
	{SentenceWorkflowIsStartedOnCommit, typeOfEngine, "WorkflowIsStartedOnCommit"},
	{SentenceWorkflowIsStartedOnCommitWithParameters, typeOfEngine, "WorkflowIsStartedOnCommit"},
	{SentenceUserTriggersJob, typeOfEngine, "UserTriggersJob"},
	{SentenceUserTriggersJobWithParameters, typeOfEngine, "UserTriggersJob"},
	{SentenceWorkflowStatusShouldBe, typeOfEngine, "WorkflowStatusShouldBe"},
	{SentenceWorkflowShouldTakeAtMost, typeOfEngine, "WorkflowShouldTakeAtMost"},
	{SentenceWorkflowShouldTakeAtLeast, typeOfEngine, "WorkflowShouldTakeAtLeast"},
	{SentenceWorkflowShouldHaveAnArtifact, typeOfEngine, "WorkflowShouldHaveAnArtifact"},
	{SentenceWorkflowShouldHaveTheArtifacts, typeOfEngine, "WorkflowShouldHaveTheArtifacts"},
	{SentenceJobsShouldBe, typeOfEngine, "JobsShouldBe"},
	{SentenceJobsShouldBeExactly, typeOfEngine, "JobsShouldBeExactly"},
	{SentenceJobShouldExist, typeOfEngine, "JobShouldExist"},
	{SentenceJobStatusShouldBe, typeOfEngine, "JobStatusShouldBe"},
	{SentenceJobShouldTakeAtMost, typeOfEngine, "JobShouldTakeAtMost"},
	{SentenceJobShouldTakeAtLeast, typeOfEngine, "JobShouldTakeAtLeast"},
	{SentenceJobLogShouldContain, typeOfEngine, "JobLogShouldContain"},
	{SentenceJobLogShouldMatch, typeOfEngine, "JobLogShouldMatch"},
	{SentenceJobShouldHaveAnArtifact, typeOfEngine, "JobShouldHaveAnArtifact"},
	{SentenceJobShouldHaveTheArtifacts, typeOfEngine, "JobShouldHaveTheArtifacts"},
	{SentenceNoJobShouldExist, typeOfNegatedEngine, "JobShouldExist"},
	{SentenceJobLogShouldNotContain, typeOfNegatedEngine, "JobLogShouldContain"},
	{SentenceJobLogShouldNotMatch, typeOfNegatedEngine, "JobLogShouldMatch"},
	{SentenceWorkflowIsStartedOnMergeRequest, typeOfGitEngine, "WorkflowIsStartedOnMergeRequest"},
	{SentenceWorkflowIsStartedOnMergeRequestWithParameters, typeOfGitEngine, "WorkflowIsStartedOnMergeRequest"},
	{SentenceWorkflowShouldBeTriggered, typeOfGitEngine, "WorkflowShouldBeTriggered"},
	{SentenceNoWorkflowShouldBeTriggered, typeOfNegatedGitEngine, "WorkflowShouldBeTriggered"},
}

// embeds names the interface each contract embeds, whose sentences it inherits.
var embeds = map[reflect.Type]reflect.Type{
	typeOfGitEngine:        typeOfEngine,
	typeOfNegatedGitEngine: typeOfNegatedEngine,
}

func TestSentenceCapturesOneGroupPerMethodArgument(t *testing.T) {
	for _, tc := range sentenceCases {
		t.Run(tc.api.Name()+"."+tc.method, func(t *testing.T) {
			// Arrange
			m, ok := tc.api.MethodByName(tc.method)
			require.True(t, ok, "%s has no method %s", tc.api.Name(), tc.method)
			want := 0
			for i := 1; i < m.Type.NumIn(); i++ { // In(0) is ctx
				if in := m.Type.In(i); in != typeOfTable && in != typeOfDocString {
					want++
				}
			}

			// Act
			re, err := regexp.Compile(string(tc.sentence))

			// Assert
			require.NoError(t, err)
			assert.Equal(t, want, re.NumSubexp())
		})
	}
}

func TestSentenceCoversEveryMethod(t *testing.T) {
	for _, api := range []reflect.Type{typeOfRepository, typeOfEngine, typeOfNegatedEngine, typeOfGitEngine, typeOfNegatedGitEngine} {
		t.Run(api.Name(), func(t *testing.T) {
			// Arrange
			covered := coveredMethods(api)

			// Act
			var missing []string
			for m := range api.Methods() {
				if m.Name != "Not" && m.Name != "NotGit" && !covered[m.Name] {
					missing = append(missing, m.Name)
				}
			}

			// Assert
			assert.Empty(t, missing)
		})
	}
}

// coveredMethods names the methods of api, and of the interface it embeds, that
// sentenceCases pairs with a sentence.
func coveredMethods(api reflect.Type) map[string]bool {
	covered := map[string]bool{}
	for _, tc := range sentenceCases {
		if tc.api == api || tc.api == embeds[api] {
			covered[tc.method] = true
		}
	}
	return covered
}

func TestSentenceMatchesTheLanguageReference(t *testing.T) {
	tests := []struct {
		name     string
		sentence Sentence
		text     string
		want     []string
	}{
		{"merge request is open", SentenceMergeRequestIsOpen, `the merge request 42 is open`, []string{"42"}},
		{"file is staged", SentenceFileIsStagedWith, `the file "VERSION" is staged with:`, []string{"VERSION"}},
		{"npm version", SentenceNpmPackageVersionIsStagedAs, `the npm package version is staged as "1.2.0"`, []string{"1.2.0"}},
		{"npm version in path", SentenceNpmPackageVersionInIsStagedAs, `the npm package version in "web/package.json" is staged as "1.2.0"`, []string{"web/package.json", "1.2.0"}},
		{"maven version", SentenceMavenProjectVersionIsStagedAs, `the maven project version is staged as "2.0.0"`, []string{"2.0.0"}},
		{"maven version in path", SentenceMavenProjectVersionInIsStagedAs, `the maven project version in "core/pom.xml" is staged as "2.0.0"`, []string{"core/pom.xml", "2.0.0"}},
		{"branch", SentenceBranch, `the branch "develop"`, []string{"develop"}},
		{"new branch", SentenceNewBranch, `a new branch "feat/x" based on "develop"`, []string{"feat/x", "develop"}},
		{"new branch matching", SentenceNewBranchMatching, `a new branch matching "release/*" based on "main"`, []string{"release/*", "main"}},
		{"go version", SentenceGoVersionIsStagedAs, `the go version is staged as "1.24"`, []string{"1.24"}},
		{"go version in path", SentenceGoVersionInIsStagedAs, `the go version in "api/go.mod" is staged as "1.24"`, []string{"api/go.mod", "1.24"}},
		{"go toolchain", SentenceGoToolchainIsStagedAs, `the go toolchain is staged as "go1.24.2"`, []string{"go1.24.2"}},
		{"go toolchain in path", SentenceGoToolchainInIsStagedAs, `the go toolchain in "api/go.mod" is staged as "go1.24.2"`, []string{"api/go.mod", "go1.24.2"}},
		{"push", SentenceCommitIsPushed, `a commit is pushed`, []string{}},
		{"push with parameters", SentenceCommitIsPushedWithParameters, `a commit is pushed with parameters:`, []string{}},
		{"merge request", SentenceMergeRequestIsOpenedInto, `a merge request is opened into "main"`, []string{"main"}},
		{"merge request with parameters", SentenceMergeRequestIsOpenedIntoWithParameters, `a merge request is opened into "main" with parameters:`, []string{"main"}},
		{"project", SentenceProject, `the project "group/x"`, []string{"group/x"}},
		{"using workflow", SentenceUsingWorkflow, `using workflow "build-template"`, []string{"build-template"}},
		{"start on the branch", SentenceWorkflowIsStartedOnBranch, `the workflow is started on the branch`, []string{}},
		{"start on the branch with parameters", SentenceWorkflowIsStartedOnBranchWithParameters, `the workflow is started on the branch with parameters:`, []string{}},
		{"start on the commit", SentenceWorkflowIsStartedOnCommit, `the workflow is started on the commit`, []string{}},
		{"start on the merge request", SentenceWorkflowIsStartedOnMergeRequest, `the workflow is started on the merge request`, []string{}},
		{"trigger job with parameters", SentenceUserTriggersJobWithParameters, `a user triggers job "deploy" with parameters:`, []string{"deploy"}},
		{"start on the commit with parameters", SentenceWorkflowIsStartedOnCommitWithParameters, `the workflow is started on the commit with parameters:`, []string{}},
		{"start on the merge request with parameters", SentenceWorkflowIsStartedOnMergeRequestWithParameters, `the workflow is started on the merge request with parameters:`, []string{}},
		{"trigger job", SentenceUserTriggersJob, `a user triggers job "deploy"`, []string{"deploy"}},
		{"workflow triggered", SentenceWorkflowShouldBeTriggered, `a workflow should be triggered`, []string{}},
		{"workflow status", SentenceWorkflowStatusShouldBe, `the workflow status should be SUCCEEDED`, []string{"SUCCEEDED"}},
		{"workflow at most", SentenceWorkflowShouldTakeAtMost, `the workflow should take at most 1h30m`, []string{"1h30m"}},
		{"workflow at least", SentenceWorkflowShouldTakeAtLeast, `the workflow should take at least 90s`, []string{"90s"}},
		{"workflow artifact", SentenceWorkflowShouldHaveAnArtifact, `the workflow should have an artifact "report.xml"`, []string{"report.xml"}},
		{"workflow artifacts", SentenceWorkflowShouldHaveTheArtifacts, `the workflow should have the artifacts:`, []string{}},
		{"jobs", SentenceJobsShouldBe, `the jobs should be:`, []string{}},
		{"jobs exactly", SentenceJobsShouldBeExactly, `the jobs should be exactly:`, []string{}},
		{"job exists", SentenceJobShouldExist, `job "unit-test" should exist`, []string{"unit-test"}},
		{"matrix job status", SentenceJobStatusShouldBe, `job "unit-test[linux, 18]" status should be SUCCEEDED`, []string{"unit-test[linux, 18]", "SUCCEEDED"}},
		{"job at most", SentenceJobShouldTakeAtMost, `job "build" should take at most 5m`, []string{"build", "5m"}},
		{"job at least", SentenceJobShouldTakeAtLeast, `job "build" should take at least 1m`, []string{"build", "1m"}},
		{"job log contains", SentenceJobLogShouldContain, `job "publish" log should contain "1.2.0"`, []string{"publish", "1.2.0"}},
		{"job log with escaped quote", SentenceJobLogShouldContain, `job "publish" log should contain "say \"hi\""`, []string{"publish", `say \"hi\"`}},
		{"job log matches", SentenceJobLogShouldMatch, `job "unit-test" log should match "ok\s+\d+"`, []string{"unit-test", `ok\s+\d+`}},
		{"job artifact", SentenceJobShouldHaveAnArtifact, `job "build" should have an artifact "app.tar"`, []string{"build", "app.tar"}},
		{"job artifacts", SentenceJobShouldHaveTheArtifacts, `job "build" should have the artifacts:`, []string{"build"}},
		{"no workflow", SentenceNoWorkflowShouldBeTriggered, `no workflow should be triggered`, []string{}},
		{"no job", SentenceNoJobShouldExist, `no job "deploy" should exist`, []string{"deploy"}},
		{"log does not contain", SentenceJobLogShouldNotContain, `job "unit-test" log should not contain "FAIL"`, []string{"unit-test", "FAIL"}},
		{"log does not match", SentenceJobLogShouldNotMatch, `job "unit-test" log should not match "panic:"`, []string{"unit-test", "panic:"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			re := regexp.MustCompile(string(tt.sentence))

			// Act
			got := re.FindStringSubmatch(tt.text)

			// Assert
			require.NotNil(t, got, "%q does not match %q", tt.text, tt.sentence)
			assert.Equal(t, tt.want, got[1:])
		})
	}
}

func TestSentenceRejectsAnotherForm(t *testing.T) {
	tests := []struct {
		name     string
		sentence Sentence
		text     string
	}{
		{"a branch is not a new branch", SentenceBranch, `the branch a new branch "feat/x" based on "develop"`},
		{"a new branch is not a new branch matching", SentenceNewBranch, `a new branch matching "release/*" based on "main"`},
		{"a push names no branch", SentenceCommitIsPushed, `a commit is pushed to "develop"`},
		{"a push without parameters takes no table", SentenceCommitIsPushed, `a commit is pushed with parameters:`},
		{"a push with parameters needs its table", SentenceCommitIsPushedWithParameters, `a commit is pushed`},
		{"a merge request without parameters takes no table", SentenceMergeRequestIsOpenedInto, `a merge request is opened into "main" with parameters:`},
		{"a start without parameters takes no table", SentenceWorkflowIsStartedOnBranch, `the workflow is started on the branch with parameters:`},
		{"a merge request start with parameters needs its table", SentenceWorkflowIsStartedOnMergeRequestWithParameters, `the workflow is started on the merge request`},
		{"a trigger without parameters takes no table", SentenceUserTriggersJob, `a user triggers job "deploy" with parameters:`},
		{"a trigger with parameters needs its table", SentenceUserTriggersJobWithParameters, `a user triggers job "deploy"`},
		{"a merge request names no source", SentenceMergeRequestIsOpenedInto, `a merge request is opened from "develop" into "main"`},
		{"the project names no service", SentenceProject, `the project "group/x" on "internal-gitlab"`},
		{"a start names its target", SentenceWorkflowIsStartedOnBranch, `the workflow is started`},
		{"the branch is not the commit", SentenceWorkflowIsStartedOnBranch, `the workflow is started on the commit`},
		{"positive log is not negated", SentenceJobLogShouldContain, `job "unit-test" log should not contain "FAIL"`},
		{"jobs is not jobs exactly", SentenceJobsShouldBe, `the jobs should be exactly:`},
		{"within is gone", SentenceWorkflowStatusShouldBe, `the workflow status should be SUCCEEDED, within 20m`},
		{"within is gone from tables", SentenceJobsShouldBe, `the jobs should be, within 20m:`},
		{"once available within is gone", SentenceUserTriggersJob, `a user triggers job "deploy" once available within 10m`},
		{"the passive trigger is gone", SentenceUserTriggersJob, `job "deploy" is run`},
		{"unquoted value", SentenceProject, `the project group/x`},
		{"a scenario names no engine", SentenceUsingWorkflow, `the workflow engine "argo-prod"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			re := regexp.MustCompile(string(tt.sentence))

			// Act
			got := re.MatchString(tt.text)

			// Assert
			assert.False(t, got)
		})
	}
}
