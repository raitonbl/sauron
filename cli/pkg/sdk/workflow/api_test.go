package workflow

import (
	"reflect"
	"regexp"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	typeOfGitAPI             = reflect.TypeFor[GitAPI]()
	typeOfWorkflowAPI        = reflect.TypeFor[WorkflowAPI]()
	typeOfNegatedWorkflowAPI = reflect.TypeFor[NegatedWorkflowAPI]()
	typeOfTable              = reflect.TypeFor[*godog.Table]()
	typeOfDocString          = reflect.TypeFor[*godog.DocString]()
)

// sentenceCases pairs every sentence with the method that implements it.
var sentenceCases = []struct {
	sentence Sentence
	api      reflect.Type
	method   string
}{
	{SentenceMergeRequestIsOpen, typeOfGitAPI, "MergeRequestIsOpen"},
	{SentenceFileIsStagedWith, typeOfGitAPI, "FileIsStagedWith"},
	{SentenceNpmPackageVersionIsStagedAs, typeOfGitAPI, "NpmPackageVersionIsStagedAs"},
	{SentenceNpmPackageVersionInIsStagedAs, typeOfGitAPI, "NpmPackageVersionInIsStagedAs"},
	{SentenceMavenProjectVersionIsStagedAs, typeOfGitAPI, "MavenProjectVersionIsStagedAs"},
	{SentenceMavenProjectVersionInIsStagedAs, typeOfGitAPI, "MavenProjectVersionInIsStagedAs"},
	{SentenceMergeRequestIsOpenedFromBranch, typeOfGitAPI, "MergeRequestIsOpenedFromBranch"},
	{SentenceMergeRequestIsOpenedFromNewBranch, typeOfGitAPI, "MergeRequestIsOpenedFromNewBranch"},
	{SentenceMergeRequestIsOpenedFromNewBranchMatching, typeOfGitAPI, "MergeRequestIsOpenedFromNewBranchMatching"},
	{SentenceCommitIsPushedToBranch, typeOfGitAPI, "CommitIsPushedToBranch"},
	{SentenceCommitIsPushedToNewBranch, typeOfGitAPI, "CommitIsPushedToNewBranch"},
	{SentenceCommitIsPushedToNewBranchMatching, typeOfGitAPI, "CommitIsPushedToNewBranchMatching"},
	{SentenceCommitIsPushedToMergeRequest, typeOfGitAPI, "CommitIsPushedToMergeRequest"},
	{SentenceProject, typeOfWorkflowAPI, "Project"},
	{SentenceUsingWorkflow, typeOfWorkflowAPI, "UsingWorkflow"},
	{SentenceWorkflowIsSubmitted, typeOfWorkflowAPI, "WorkflowIsSubmitted"},
	{SentenceUserTriggersJob, typeOfWorkflowAPI, "UserTriggersJob"},
	{SentenceNewWorkflowIsRequestedForMergeRequest, typeOfWorkflowAPI, "NewWorkflowIsRequestedForMergeRequest"},
	{SentenceWorkflowShouldBeTriggered, typeOfWorkflowAPI, "WorkflowShouldBeTriggered"},
	{SentenceWorkflowStatusShouldBe, typeOfWorkflowAPI, "WorkflowStatusShouldBe"},
	{SentenceWorkflowShouldTakeAtMost, typeOfWorkflowAPI, "WorkflowShouldTakeAtMost"},
	{SentenceWorkflowShouldTakeAtLeast, typeOfWorkflowAPI, "WorkflowShouldTakeAtLeast"},
	{SentenceWorkflowShouldHaveAnArtifact, typeOfWorkflowAPI, "WorkflowShouldHaveAnArtifact"},
	{SentenceWorkflowShouldHaveTheArtifacts, typeOfWorkflowAPI, "WorkflowShouldHaveTheArtifacts"},
	{SentenceJobsShouldBe, typeOfWorkflowAPI, "JobsShouldBe"},
	{SentenceJobsShouldBeExactly, typeOfWorkflowAPI, "JobsShouldBeExactly"},
	{SentenceJobShouldExist, typeOfWorkflowAPI, "JobShouldExist"},
	{SentenceJobStatusShouldBe, typeOfWorkflowAPI, "JobStatusShouldBe"},
	{SentenceJobShouldTakeAtMost, typeOfWorkflowAPI, "JobShouldTakeAtMost"},
	{SentenceJobShouldTakeAtLeast, typeOfWorkflowAPI, "JobShouldTakeAtLeast"},
	{SentenceJobLogShouldContain, typeOfWorkflowAPI, "JobLogShouldContain"},
	{SentenceJobLogShouldMatch, typeOfWorkflowAPI, "JobLogShouldMatch"},
	{SentenceJobShouldHaveAnArtifact, typeOfWorkflowAPI, "JobShouldHaveAnArtifact"},
	{SentenceJobShouldHaveTheArtifacts, typeOfWorkflowAPI, "JobShouldHaveTheArtifacts"},
	{SentenceNoWorkflowShouldBeTriggered, typeOfNegatedWorkflowAPI, "WorkflowShouldBeTriggered"},
	{SentenceNoJobShouldExist, typeOfNegatedWorkflowAPI, "JobShouldExist"},
	{SentenceJobLogShouldNotContain, typeOfNegatedWorkflowAPI, "JobLogShouldContain"},
	{SentenceJobLogShouldNotMatch, typeOfNegatedWorkflowAPI, "JobLogShouldMatch"},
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
	for _, api := range []reflect.Type{typeOfGitAPI, typeOfWorkflowAPI, typeOfNegatedWorkflowAPI} {
		t.Run(api.Name(), func(t *testing.T) {
			// Arrange
			covered := coveredMethods(api)

			// Act
			var missing []string
			for m := range api.Methods() {
				if m.Name != "Not" && !covered[m.Name] {
					missing = append(missing, m.Name)
				}
			}

			// Assert
			assert.Empty(t, missing)
		})
	}
}

// coveredMethods names the methods of api that sentenceCases pairs with a sentence.
func coveredMethods(api reflect.Type) map[string]bool {
	covered := map[string]bool{}
	for _, tc := range sentenceCases {
		if tc.api == api {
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
		{"merge request from branch", SentenceMergeRequestIsOpenedFromBranch, `a merge request is opened from "develop" into "main"`, []string{"develop", "main"}},
		{"merge request with timeout and parameters", SentenceMergeRequestIsOpenedFromBranch, `a merge request is opened from "develop" into "main", within 5m with parameters:`, []string{"develop", "main"}},
		{"merge request from new branch", SentenceMergeRequestIsOpenedFromNewBranch, `a merge request is opened from a new branch "feat/x" based on "develop" into "main"`, []string{"feat/x", "develop", "main"}},
		{"merge request from matching branch", SentenceMergeRequestIsOpenedFromNewBranchMatching, `a merge request is opened from a new branch matching "feat/*" based on "develop" into "main"`, []string{"feat/*", "develop", "main"}},
		{"push to branch", SentenceCommitIsPushedToBranch, `a commit is pushed to "develop"`, []string{"develop"}},
		{"push to new branch", SentenceCommitIsPushedToNewBranch, `a commit is pushed to a new branch "feat/x" based on "develop"`, []string{"feat/x", "develop"}},
		{"push to matching branch", SentenceCommitIsPushedToNewBranchMatching, `a commit is pushed to a new branch matching "release/*" based on "main"`, []string{"release/*", "main"}},
		{"push to merge request", SentenceCommitIsPushedToMergeRequest, `a commit is pushed to the merge request`, []string{}},
		{"project", SentenceProject, `the project "group/x" on service "internal-gitlab"`, []string{"group/x", "internal-gitlab"}},
		{"using workflow", SentenceUsingWorkflow, `using workflow "build-template"`, []string{"build-template"}},
		{"submit with parameters", SentenceWorkflowIsSubmitted, `the workflow is submitted with parameters:`, []string{}},
		{"trigger job", SentenceUserTriggersJob, `a user triggers job "deploy"`, []string{"deploy"}},
		{"trigger job once available", SentenceUserTriggersJob, `a user triggers job "deploy" once available within 10m with parameters:`, []string{"deploy"}},
		{"new workflow for merge request", SentenceNewWorkflowIsRequestedForMergeRequest, `a new workflow is requested for the merge request`, []string{}},
		{"workflow triggered", SentenceWorkflowShouldBeTriggered, `a workflow should be triggered, within 5m`, []string{}},
		{"workflow status", SentenceWorkflowStatusShouldBe, `the workflow status should be SUCCEEDED, within 20m`, []string{"SUCCEEDED"}},
		{"workflow at most", SentenceWorkflowShouldTakeAtMost, `the workflow should take at most 1h30m`, []string{"1h30m"}},
		{"workflow at least", SentenceWorkflowShouldTakeAtLeast, `the workflow should take at least 90s`, []string{"90s"}},
		{"workflow artifact", SentenceWorkflowShouldHaveAnArtifact, `the workflow should have an artifact "report.xml"`, []string{"report.xml"}},
		{"workflow artifacts", SentenceWorkflowShouldHaveTheArtifacts, `the workflow should have the artifacts:`, []string{}},
		{"jobs with timeout", SentenceJobsShouldBe, `the jobs should be, within 20m:`, []string{}},
		{"jobs exactly", SentenceJobsShouldBeExactly, `the jobs should be exactly:`, []string{}},
		{"job exists", SentenceJobShouldExist, `job "unit-test" should exist`, []string{"unit-test"}},
		{"matrix job status", SentenceJobStatusShouldBe, `job "unit-test[linux, 18]" status should be SUCCEEDED, within 20m`, []string{"unit-test[linux, 18]", "SUCCEEDED"}},
		{"job at most with timeout", SentenceJobShouldTakeAtMost, `job "build" should take at most 5m, within 30m`, []string{"build", "5m"}},
		{"job at least", SentenceJobShouldTakeAtLeast, `job "build" should take at least 1m`, []string{"build", "1m"}},
		{"job log contains", SentenceJobLogShouldContain, `job "publish" log should contain "1.2.0"`, []string{"publish", "1.2.0"}},
		{"job log with escaped quote", SentenceJobLogShouldContain, `job "publish" log should contain "say \"hi\""`, []string{"publish", `say \"hi\"`}},
		{"job log matches", SentenceJobLogShouldMatch, `job "unit-test" log should match "ok\s+\d+"`, []string{"unit-test", `ok\s+\d+`}},
		{"job artifact", SentenceJobShouldHaveAnArtifact, `job "build" should have an artifact "app.tar"`, []string{"build", "app.tar"}},
		{"job artifacts", SentenceJobShouldHaveTheArtifacts, `job "build" should have the artifacts, within 10m:`, []string{"build"}},
		{"no workflow", SentenceNoWorkflowShouldBeTriggered, `no workflow should be triggered, within 5m`, []string{}},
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
		{"existing branch is not a new branch", SentenceMergeRequestIsOpenedFromBranch, `a merge request is opened from a new branch "feat/x" based on "develop" into "main"`},
		{"existing branch push is not a new branch push", SentenceCommitIsPushedToBranch, `a commit is pushed to a new branch "feat/x" based on "develop"`},
		{"a branch push is not a merge request push", SentenceCommitIsPushedToBranch, `a commit is pushed to the merge request`},
		{"positive log is not negated", SentenceJobLogShouldContain, `job "unit-test" log should not contain "FAIL"`},
		{"jobs is not jobs exactly", SentenceJobsShouldBe, `the jobs should be exactly:`},
		{"trigger takes no plain within", SentenceUserTriggersJob, `a user triggers job "deploy", within 10m`},
		{"the passive trigger is gone", SentenceUserTriggersJob, `job "deploy" is run`},
		{"unquoted value", SentenceProject, `the project group/x on service "internal-gitlab"`},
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
