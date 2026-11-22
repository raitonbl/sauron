package integration

import (
	"reflect"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/service"
	"github.com/delfimarime/hecate/plugin-sdk/step"
)

var (
	typeOfRepository = reflect.TypeFor[service.Repository]()
	typeOfEngine     = reflect.TypeFor[service.Engine]()
	typeOfGitEngine  = reflect.TypeFor[service.GitEngine]()
)

// globOf is s as a step.Glob, which it must be.
func globOf(s string) step.Glob {
	g, err := step.ParseGlob(s)
	if err != nil {
		panic(err)
	}
	return g
}

// sentenceCase pairs a sentence with the method that implements it, the arguments
// after ctx the method receives when call fills the sentence, and the rows of its
// table, the header first, when it has one.
type sentenceCase struct {
	sentence Sentence
	api      reflect.Type
	method   string
	args     []any
	table    [][]string
}

var (
	variablesTable = [][]string{{"name", "value"}, {"TARGET", "staging"}}
	artifactsTable = [][]string{{"artifact"}, {"report"}}
	jobsTable      = [][]string{{"name", "runs after", "start", "status"}, {"deploy", "lint, test", "MANUAL", "WAITING"}}

	variables = []service.Variable{{Name: "TARGET", Value: "staging"}}
	jobRows   = []service.JobRow{{Name: "deploy", RunsAfter: []string{"lint", "test"}, Start: service.StartManual, Status: service.StatusWaiting}}
)

// sentenceCases pairs every sentence with the method that implements it.
var sentenceCases = []sentenceCase{
	{SentenceProject, typeOfRepository, "Project", []any{"v1"}, nil},
	{SentenceMergeRequestIsOpen, typeOfRepository, "MergeRequestIsOpen", []any{1}, nil},
	{SentenceBranch, typeOfRepository, "Branch", []any{"v1"}, nil},
	{SentenceNewBranch, typeOfRepository, "NewBranch", []any{"v1", "v2"}, nil},
	{SentenceNewBranchMatching, typeOfRepository, "NewBranchMatching", []any{globOf("v1"), "v2"}, nil},
	{SentenceFileIsStagedWith, typeOfRepository, "FileIsStagedWith", []any{"v1", step.DocString{}}, nil},
	{SentenceNpmPackageVersionIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemNPM, "", "v1"}, nil},
	{SentenceNpmPackageVersionInIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemNPM, "v1", "v2"}, nil},
	{SentenceMavenProjectVersionIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemMaven, "", "v1"}, nil},
	{SentenceMavenProjectVersionInIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemMaven, "v1", "v2"}, nil},
	{SentenceGoVersionIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemGo, "", "v1"}, nil},
	{SentenceGoVersionInIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemGo, "v1", "v2"}, nil},
	{SentenceGoToolchainIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemGoToolchain, "", "v1"}, nil},
	{SentenceGoToolchainInIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemGoToolchain, "v1", "v2"}, nil},
	{SentenceCommitIsPushed, typeOfRepository, "CommitIsPushed", []any{}, nil},
	{SentenceMergeRequestIsOpenedInto, typeOfRepository, "MergeRequestIsOpenedInto", []any{"v1"}, nil},
	{SentenceUsingWorkflow, typeOfEngine, "UsingWorkflow", []any{globOf("v1")}, nil},
	{SentenceWorkflowIsStartedOnBranch, typeOfEngine, "WorkflowIsStartedOnBranch", []any{[]service.Variable(nil)}, nil},
	{SentenceWorkflowIsStartedOnBranchWithVariables, typeOfEngine, "WorkflowIsStartedOnBranch", []any{variables}, variablesTable},
	{SentenceWorkflowIsStartedOnCommit, typeOfEngine, "WorkflowIsStartedOnCommit", []any{[]service.Variable(nil)}, nil},
	{SentenceWorkflowIsStartedOnCommitWithVariables, typeOfEngine, "WorkflowIsStartedOnCommit", []any{variables}, variablesTable},
	{SentenceUserTriggersJob, typeOfEngine, "UserTriggersJob", []any{"v1", []service.Variable(nil)}, nil},
	{SentenceUserTriggersJobWithVariables, typeOfEngine, "UserTriggersJob", []any{"v1", variables}, variablesTable},
	{SentenceWorkflowStatusShouldBe, typeOfEngine, "WorkflowStatusShouldBe", []any{service.StatusSucceeded}, nil},
	{SentenceWorkflowShouldTakeAtMost, typeOfEngine, "WorkflowShouldTakeAtMost", []any{time.Minute}, nil},
	{SentenceWorkflowShouldTakeAtLeast, typeOfEngine, "WorkflowShouldTakeAtLeast", []any{time.Minute}, nil},
	{SentenceWorkflowShouldHaveAnArtifact, typeOfEngine, "WorkflowShouldHaveAnArtifact", []any{"v1"}, nil},
	{SentenceWorkflowShouldHaveTheArtifacts, typeOfEngine, "WorkflowShouldHaveTheArtifacts", []any{[]string{"report"}}, artifactsTable},
	{SentenceJobsShouldBe, typeOfEngine, "JobsShouldBe", []any{jobRows}, jobsTable},
	{SentenceJobsShouldBeExactly, typeOfEngine, "JobsShouldBeExactly", []any{jobRows}, jobsTable},
	{SentenceJobShouldExist, typeOfEngine, "JobShouldExist", []any{"v1"}, nil},
	{SentenceNoJobShouldExist, typeOfEngine, "NoJobShouldExist", []any{"v1"}, nil},
	{SentenceJobStatusShouldBe, typeOfEngine, "JobStatusShouldBe", []any{"v1", service.StatusSucceeded}, nil},
	{SentenceJobShouldTakeAtMost, typeOfEngine, "JobShouldTakeAtMost", []any{"v1", time.Minute}, nil},
	{SentenceJobShouldTakeAtLeast, typeOfEngine, "JobShouldTakeAtLeast", []any{"v1", time.Minute}, nil},
	{SentenceJobLogShouldContain, typeOfEngine, "JobLogShouldContain", []any{"v1", "v2"}, nil},
	{SentenceJobLogShouldNotContain, typeOfEngine, "JobLogShouldNotContain", []any{"v1", "v2"}, nil},
	{SentenceJobLogShouldMatch, typeOfEngine, "JobLogShouldMatch", []any{"v1", regexp.MustCompile("v2")}, nil},
	{SentenceJobLogShouldNotMatch, typeOfEngine, "JobLogShouldNotMatch", []any{"v1", regexp.MustCompile("v2")}, nil},
	{SentenceJobShouldHaveAnArtifact, typeOfEngine, "JobShouldHaveAnArtifact", []any{"v1", "v2"}, nil},
	{SentenceJobShouldHaveTheArtifacts, typeOfEngine, "JobShouldHaveTheArtifacts", []any{"v1", []string{"report"}}, artifactsTable},
	{SentenceWorkflowIsStartedOnMergeRequest, typeOfGitEngine, "WorkflowIsStartedOnMergeRequest", []any{}, nil},
	{SentenceWorkflowShouldBeTriggered, typeOfGitEngine, "WorkflowShouldBeTriggered", []any{}, nil},
	{SentenceNoWorkflowShouldBeTriggered, typeOfGitEngine, "NoWorkflowShouldBeTriggered", []any{}, nil},
}

// embeds names the interfaces each contract embeds, whose sentences it inherits.
var embeds = map[reflect.Type][]reflect.Type{
	typeOfGitEngine: {typeOfEngine},
}

func TestSentenceCoversEveryMethod(t *testing.T) {
	for _, api := range []reflect.Type{typeOfRepository, typeOfEngine, typeOfGitEngine} {
		t.Run(api.Name(), func(t *testing.T) {
			// Arrange
			covered := coveredMethods(api)

			// Act
			var missing []string
			for m := range api.Methods() {
				if !covered[m.Name] {
					missing = append(missing, m.Name)
				}
			}

			// Assert
			assert.Empty(t, missing)
		})
	}
}

// coveredMethods names the methods of api, and of the interfaces it embeds, that
// sentenceCases pairs with a sentence.
func coveredMethods(api reflect.Type) map[string]bool {
	covered := map[string]bool{}
	for _, tc := range sentenceCases {
		if tc.api == api || slices.Contains(embeds[api], tc.api) {
			covered[tc.method] = true
		}
	}
	return covered
}

func TestGitSentencesAreTheGitEngines(t *testing.T) {
	// Arrange
	var want []Sentence
	for _, tc := range sentenceCases {
		if tc.api == typeOfGitEngine {
			want = append(want, tc.sentence)
		}
	}

	// Act
	got := gitSentences

	// Assert
	assert.ElementsMatch(t, want, got)
}

func TestGitOnly(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{name: "start on the merge request", text: "the workflow is started on the merge request", want: true},
		{name: "workflow triggered", text: "a workflow should be triggered", want: true},
		{name: "no workflow triggered", text: "no workflow should be triggered", want: true},
		{name: "a sentence every engine carries out", text: "the workflow is started on the branch"},
		{name: "a Git-only sentence inside another text", text: "then a workflow should be triggered twice"},
		{name: "not a sentence", text: "anything"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := GitOnly(tt.text)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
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
		{"merge request", SentenceMergeRequestIsOpenedInto, `a merge request is opened into "main"`, []string{"main"}},
		{"project", SentenceProject, `the project "group/x"`, []string{"group/x"}},
		{"using workflow", SentenceUsingWorkflow, `using workflow "build-template"`, []string{"build-template"}},
		{"start on the branch", SentenceWorkflowIsStartedOnBranch, `the workflow is started on the branch`, []string{}},
		{"start on the branch with variables", SentenceWorkflowIsStartedOnBranchWithVariables, `the workflow is started on the branch with the variables:`, []string{}},
		{"start on the commit", SentenceWorkflowIsStartedOnCommit, `the workflow is started on the commit`, []string{}},
		{"start on the merge request", SentenceWorkflowIsStartedOnMergeRequest, `the workflow is started on the merge request`, []string{}},
		{"trigger job with variables", SentenceUserTriggersJobWithVariables, `a user triggers job "deploy" with the variables:`, []string{"deploy"}},
		{"start on the commit with variables", SentenceWorkflowIsStartedOnCommitWithVariables, `the workflow is started on the commit with the variables:`, []string{}},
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
			re := regexp.MustCompile(tt.sentence.Regexp())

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
		{"a push takes no variables", SentenceCommitIsPushed, `a commit is pushed with the variables:`},
		{"a merge request start takes no variables", SentenceWorkflowIsStartedOnMergeRequest, `the workflow is started on the merge request with the variables:`},
		{"a merge request takes no variables", SentenceMergeRequestIsOpenedInto, `a merge request is opened into "main" with the variables:`},
		{"a start without variables takes no table", SentenceWorkflowIsStartedOnBranch, `the workflow is started on the branch with the variables:`},
		{"a trigger without variables takes no table", SentenceUserTriggersJob, `a user triggers job "deploy" with the variables:`},
		{"a trigger with variables needs its table", SentenceUserTriggersJobWithVariables, `a user triggers job "deploy"`},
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
			re := regexp.MustCompile(tt.sentence.Regexp())

			// Act
			got := re.MatchString(tt.text)

			// Assert
			assert.False(t, got)
		})
	}
}
