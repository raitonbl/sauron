package integration

import (
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	gherkin "github.com/cucumber/gherkin/go/v42"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
	"github.com/delfimarime/hecate/cli/internal/integration/service"
	"github.com/delfimarime/hecate/plugin-sdk/step"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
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
	sentence sentence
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
	{sentenceProject, typeOfRepository, "Project", []any{"v1"}, nil},
	{sentenceMergeRequestIsOpen, typeOfRepository, "MergeRequestIsOpen", []any{1}, nil},
	{sentenceBranch, typeOfRepository, "Branch", []any{"v1"}, nil},
	{sentenceNewBranch, typeOfRepository, "NewBranch", []any{"v1", "v2"}, nil},
	{sentenceNewBranchMatching, typeOfRepository, "NewBranchMatching", []any{globOf("v1"), "v2"}, nil},
	{sentenceFileIsStagedWith, typeOfRepository, "FileIsStagedWith", []any{"v1", step.DocString{}}, nil},
	{sentenceNpmPackageVersionIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemNPM, "", "v1"}, nil},
	{sentenceNpmPackageVersionInIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemNPM, "v1", "v2"}, nil},
	{sentenceMavenProjectVersionIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemMaven, "", "v1"}, nil},
	{sentenceMavenProjectVersionInIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemMaven, "v1", "v2"}, nil},
	{sentenceGoVersionIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemGo, "", "v1"}, nil},
	{sentenceGoVersionInIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemGo, "v1", "v2"}, nil},
	{sentenceGoToolchainIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemGoToolchain, "", "v1"}, nil},
	{sentenceGoToolchainInIsStagedAs, typeOfRepository, "VersionIsStaged", []any{service.EcosystemGoToolchain, "v1", "v2"}, nil},
	{sentenceCommitIsPushed, typeOfRepository, "CommitIsPushed", []any{}, nil},
	{sentenceMergeRequestIsOpenedInto, typeOfRepository, "MergeRequestIsOpenedInto", []any{"v1"}, nil},
	{sentenceUsingWorkflow, typeOfEngine, "UsingWorkflow", []any{globOf("v1")}, nil},
	{sentenceWorkflowIsStartedOnBranch, typeOfEngine, "WorkflowIsStartedOnBranch", []any{[]service.Variable(nil)}, nil},
	{sentenceWorkflowIsStartedOnBranchWithVariables, typeOfEngine, "WorkflowIsStartedOnBranch", []any{variables}, variablesTable},
	{sentenceWorkflowIsStartedOnCommit, typeOfEngine, "WorkflowIsStartedOnCommit", []any{[]service.Variable(nil)}, nil},
	{sentenceWorkflowIsStartedOnCommitWithVariables, typeOfEngine, "WorkflowIsStartedOnCommit", []any{variables}, variablesTable},
	{sentenceUserTriggersJob, typeOfEngine, "UserTriggersJob", []any{"v1", []service.Variable(nil)}, nil},
	{sentenceUserTriggersJobWithVariables, typeOfEngine, "UserTriggersJob", []any{"v1", variables}, variablesTable},
	{sentenceWorkflowStatusShouldBe, typeOfEngine, "WorkflowStatusShouldBe", []any{service.StatusSucceeded}, nil},
	{sentenceWorkflowShouldTakeAtMost, typeOfEngine, "WorkflowShouldTakeAtMost", []any{time.Minute}, nil},
	{sentenceWorkflowShouldTakeAtLeast, typeOfEngine, "WorkflowShouldTakeAtLeast", []any{time.Minute}, nil},
	{sentenceWorkflowShouldHaveAnArtifact, typeOfEngine, "WorkflowShouldHaveAnArtifact", []any{"v1"}, nil},
	{sentenceWorkflowShouldHaveTheArtifacts, typeOfEngine, "WorkflowShouldHaveTheArtifacts", []any{[]string{"report"}}, artifactsTable},
	{sentenceJobsShouldBe, typeOfEngine, "JobsShouldBe", []any{jobRows}, jobsTable},
	{sentenceJobsShouldBeExactly, typeOfEngine, "JobsShouldBeExactly", []any{jobRows}, jobsTable},
	{sentenceJobShouldExist, typeOfEngine, "JobShouldExist", []any{"v1"}, nil},
	{sentenceNoJobShouldExist, typeOfEngine, "NoJobShouldExist", []any{"v1"}, nil},
	{sentenceJobStatusShouldBe, typeOfEngine, "JobStatusShouldBe", []any{"v1", service.StatusSucceeded}, nil},
	{sentenceJobShouldTakeAtMost, typeOfEngine, "JobShouldTakeAtMost", []any{"v1", time.Minute}, nil},
	{sentenceJobShouldTakeAtLeast, typeOfEngine, "JobShouldTakeAtLeast", []any{"v1", time.Minute}, nil},
	{sentenceJobLogShouldContain, typeOfEngine, "JobLogShouldContain", []any{"v1", "v2"}, nil},
	{sentenceJobLogShouldNotContain, typeOfEngine, "JobLogShouldNotContain", []any{"v1", "v2"}, nil},
	{sentenceJobLogShouldMatch, typeOfEngine, "JobLogShouldMatch", []any{"v1", regexp.MustCompile("v2")}, nil},
	{sentenceJobLogShouldNotMatch, typeOfEngine, "JobLogShouldNotMatch", []any{"v1", regexp.MustCompile("v2")}, nil},
	{sentenceJobShouldHaveAnArtifact, typeOfEngine, "JobShouldHaveAnArtifact", []any{"v1", "v2"}, nil},
	{sentenceJobShouldHaveTheArtifacts, typeOfEngine, "JobShouldHaveTheArtifacts", []any{"v1", []string{"report"}}, artifactsTable},
	{sentenceWorkflowIsStartedOnMergeRequest, typeOfGitEngine, "WorkflowIsStartedOnMergeRequest", []any{}, nil},
	{sentenceWorkflowShouldBeTriggered, typeOfGitEngine, "WorkflowShouldBeTriggered", []any{}, nil},
	{sentenceNoWorkflowShouldBeTriggered, typeOfGitEngine, "NoWorkflowShouldBeTriggered", []any{}, nil},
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

func TestGitBindingsAreTheGitEngines(t *testing.T) {
	// Arrange
	var want []sentence
	for _, tc := range sentenceCases {
		if tc.api == typeOfGitEngine {
			want = append(want, tc.sentence)
		}
	}

	// Act
	var got []sentence
	for _, gb := range gitBindings {
		got = append(got, gb.sentence)
	}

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
		sentence sentence
		text     string
		want     []string
	}{
		{"merge request is open", sentenceMergeRequestIsOpen, `the merge request 42 is open`, []string{"42"}},
		{"file is staged", sentenceFileIsStagedWith, `the file "VERSION" is staged with:`, []string{"VERSION"}},
		{"npm version", sentenceNpmPackageVersionIsStagedAs, `the npm package version is staged as "1.2.0"`, []string{"1.2.0"}},
		{"npm version in path", sentenceNpmPackageVersionInIsStagedAs, `the npm package version in "web/package.json" is staged as "1.2.0"`, []string{"web/package.json", "1.2.0"}},
		{"maven version", sentenceMavenProjectVersionIsStagedAs, `the maven project version is staged as "2.0.0"`, []string{"2.0.0"}},
		{"maven version in path", sentenceMavenProjectVersionInIsStagedAs, `the maven project version in "core/pom.xml" is staged as "2.0.0"`, []string{"core/pom.xml", "2.0.0"}},
		{"branch", sentenceBranch, `the branch "develop"`, []string{"develop"}},
		{"new branch", sentenceNewBranch, `a new branch "feat/x" based on "develop"`, []string{"feat/x", "develop"}},
		{"new branch matching", sentenceNewBranchMatching, `a new branch matching "release/*" based on "main"`, []string{"release/*", "main"}},
		{"go version", sentenceGoVersionIsStagedAs, `the go version is staged as "1.24"`, []string{"1.24"}},
		{"go version in path", sentenceGoVersionInIsStagedAs, `the go version in "api/go.mod" is staged as "1.24"`, []string{"api/go.mod", "1.24"}},
		{"go toolchain", sentenceGoToolchainIsStagedAs, `the go toolchain is staged as "go1.24.2"`, []string{"go1.24.2"}},
		{"go toolchain in path", sentenceGoToolchainInIsStagedAs, `the go toolchain in "api/go.mod" is staged as "go1.24.2"`, []string{"api/go.mod", "go1.24.2"}},
		{"push", sentenceCommitIsPushed, `a commit is pushed`, []string{}},
		{"merge request", sentenceMergeRequestIsOpenedInto, `a merge request is opened into "main"`, []string{"main"}},
		{"project", sentenceProject, `the project "group/x"`, []string{"group/x"}},
		{"using workflow", sentenceUsingWorkflow, `using workflow "build-template"`, []string{"build-template"}},
		{"start on the branch", sentenceWorkflowIsStartedOnBranch, `the workflow is started on the branch`, []string{}},
		{"start on the branch with variables", sentenceWorkflowIsStartedOnBranchWithVariables, `the workflow is started on the branch with the variables:`, []string{}},
		{"start on the commit", sentenceWorkflowIsStartedOnCommit, `the workflow is started on the commit`, []string{}},
		{"start on the merge request", sentenceWorkflowIsStartedOnMergeRequest, `the workflow is started on the merge request`, []string{}},
		{"trigger job with variables", sentenceUserTriggersJobWithVariables, `a user triggers job "deploy" with the variables:`, []string{"deploy"}},
		{"start on the commit with variables", sentenceWorkflowIsStartedOnCommitWithVariables, `the workflow is started on the commit with the variables:`, []string{}},
		{"trigger job", sentenceUserTriggersJob, `a user triggers job "deploy"`, []string{"deploy"}},
		{"workflow triggered", sentenceWorkflowShouldBeTriggered, `a workflow should be triggered`, []string{}},
		{"workflow status", sentenceWorkflowStatusShouldBe, `the workflow status should be SUCCEEDED`, []string{"SUCCEEDED"}},
		{"workflow at most", sentenceWorkflowShouldTakeAtMost, `the workflow should take at most 1h30m`, []string{"1h30m"}},
		{"workflow at least", sentenceWorkflowShouldTakeAtLeast, `the workflow should take at least 90s`, []string{"90s"}},
		{"workflow artifact", sentenceWorkflowShouldHaveAnArtifact, `the workflow should have an artifact "report.xml"`, []string{"report.xml"}},
		{"workflow artifacts", sentenceWorkflowShouldHaveTheArtifacts, `the workflow should have the artifacts:`, []string{}},
		{"jobs", sentenceJobsShouldBe, `the jobs should be:`, []string{}},
		{"jobs exactly", sentenceJobsShouldBeExactly, `the jobs should be exactly:`, []string{}},
		{"job exists", sentenceJobShouldExist, `job "unit-test" should exist`, []string{"unit-test"}},
		{"matrix job status", sentenceJobStatusShouldBe, `job "unit-test[linux, 18]" status should be SUCCEEDED`, []string{"unit-test[linux, 18]", "SUCCEEDED"}},
		{"job at most", sentenceJobShouldTakeAtMost, `job "build" should take at most 5m`, []string{"build", "5m"}},
		{"job at least", sentenceJobShouldTakeAtLeast, `job "build" should take at least 1m`, []string{"build", "1m"}},
		{"job log contains", sentenceJobLogShouldContain, `job "publish" log should contain "1.2.0"`, []string{"publish", "1.2.0"}},
		{"job log with escaped quote", sentenceJobLogShouldContain, `job "publish" log should contain "say \"hi\""`, []string{"publish", `say \"hi\"`}},
		{"job log matches", sentenceJobLogShouldMatch, `job "unit-test" log should match "ok\s+\d+"`, []string{"unit-test", `ok\s+\d+`}},
		{"job artifact", sentenceJobShouldHaveAnArtifact, `job "build" should have an artifact "app.tar"`, []string{"build", "app.tar"}},
		{"job artifacts", sentenceJobShouldHaveTheArtifacts, `job "build" should have the artifacts:`, []string{"build"}},
		{"no workflow", sentenceNoWorkflowShouldBeTriggered, `no workflow should be triggered`, []string{}},
		{"no job", sentenceNoJobShouldExist, `no job "deploy" should exist`, []string{"deploy"}},
		{"log does not contain", sentenceJobLogShouldNotContain, `job "unit-test" log should not contain "FAIL"`, []string{"unit-test", "FAIL"}},
		{"log does not match", sentenceJobLogShouldNotMatch, `job "unit-test" log should not match "panic:"`, []string{"unit-test", "panic:"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			re := regexp.MustCompile(tt.sentence.regexp())

			// Act
			got := re.FindStringSubmatch(tt.text)

			// Assert
			require.NotNil(t, got, "%q does not match %q", tt.text, tt.sentence.text)
			assert.Equal(t, tt.want, got[1:])
		})
	}
}

func TestSentenceRejectsAnotherForm(t *testing.T) {
	tests := []struct {
		name     string
		sentence sentence
		text     string
	}{
		{"a branch is not a new branch", sentenceBranch, `the branch a new branch "feat/x" based on "develop"`},
		{"a new branch is not a new branch matching", sentenceNewBranch, `a new branch matching "release/*" based on "main"`},
		{"a push names no branch", sentenceCommitIsPushed, `a commit is pushed to "develop"`},
		{"a push takes no variables", sentenceCommitIsPushed, `a commit is pushed with the variables:`},
		{"a merge request start takes no variables", sentenceWorkflowIsStartedOnMergeRequest, `the workflow is started on the merge request with the variables:`},
		{"a merge request takes no variables", sentenceMergeRequestIsOpenedInto, `a merge request is opened into "main" with the variables:`},
		{"a start without variables takes no table", sentenceWorkflowIsStartedOnBranch, `the workflow is started on the branch with the variables:`},
		{"a trigger without variables takes no table", sentenceUserTriggersJob, `a user triggers job "deploy" with the variables:`},
		{"a trigger with variables needs its table", sentenceUserTriggersJobWithVariables, `a user triggers job "deploy"`},
		{"a merge request names no source", sentenceMergeRequestIsOpenedInto, `a merge request is opened from "develop" into "main"`},
		{"the project names no service", sentenceProject, `the project "group/x" on "internal-gitlab"`},
		{"a start names its target", sentenceWorkflowIsStartedOnBranch, `the workflow is started`},
		{"the branch is not the commit", sentenceWorkflowIsStartedOnBranch, `the workflow is started on the commit`},
		{"positive log is not negated", sentenceJobLogShouldContain, `job "unit-test" log should not contain "FAIL"`},
		{"jobs is not jobs exactly", sentenceJobsShouldBe, `the jobs should be exactly:`},
		{"within is gone", sentenceWorkflowStatusShouldBe, `the workflow status should be SUCCEEDED, within 20m`},
		{"within is gone from tables", sentenceJobsShouldBe, `the jobs should be, within 20m:`},
		{"once available within is gone", sentenceUserTriggersJob, `a user triggers job "deploy" once available within 10m`},
		{"the passive trigger is gone", sentenceUserTriggersJob, `job "deploy" is run`},
		{"unquoted value", sentenceProject, `the project group/x`},
		{"a scenario names no engine", sentenceUsingWorkflow, `the workflow engine "argo-prod"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			re := regexp.MustCompile(tt.sentence.regexp())

			// Act
			got := re.MatchString(tt.text)

			// Assert
			assert.False(t, got)
		})
	}
}

func TestSentenceDeclarations(t *testing.T) {
	for _, tc := range sentenceCases {
		t.Run(tc.sentence.text, func(t *testing.T) {
			// Arrange
			s := tc.sentence
			repository, engine, mocks := contracts(true)
			steps := recorder{}
			b := binder{runtime.NewBinder(nil, decoders()...)}
			bindToRepository(steps, b, repository)
			bindToEngine(steps, b, engine)

			// Act
			pickle := exampleStep(t, s)
			err := callExample(t, s, steps[s.regexp()], pickle)

			// Assert
			assert.Contains(t, []keyword{keywordGiven, keywordWhen, keywordThen}, s.keyword)
			assert.NotEmpty(t, s.description)
			require.NoError(t, err)
			if assert.Len(t, mocks[tc.api].Calls, 1) {
				assert.Equal(t, tc.method, mocks[tc.api].Calls[0].Method)
			}
		})
	}
}

// exampleStep parses s's example, written under its keyword in a scenario, as gherkin
// does, and returns its one step.
func exampleStep(t *testing.T, s sentence) *messages.PickleStep {
	t.Helper()
	lines := strings.Split(s.example, "\n")
	feature := "Feature: f\n  Scenario: s\n    " + string(s.keyword) + " " + lines[0] + "\n"
	for _, l := range lines[1:] {
		feature += "    " + l + "\n"
	}
	var next int
	newID := func() string { next++; return strconv.Itoa(next) }
	doc, err := gherkin.ParseGherkinDocument(strings.NewReader(feature), newID)
	require.NoError(t, err)
	pickles := gherkin.Pickles(*doc, "example.feature", newID)
	require.Len(t, pickles, 1)
	require.Len(t, pickles[0].Steps, 1)
	return pickles[0].Steps[0]
}

// callExample calls stepFunc, bound to s, as godog would for the example step, and
// returns its error.
func callExample(t *testing.T, s sentence, stepFunc any, step *messages.PickleStep) error {
	t.Helper()
	captures := regexp.MustCompile(s.regexp()).FindStringSubmatch(step.Text)
	require.NotNil(t, captures, "example %q does not match %q", step.Text, s.text)
	in := []reflect.Value{reflect.ValueOf(t.Context())}
	for _, c := range captures[1:] {
		in = append(in, reflect.ValueOf(c))
	}
	arg := step.Argument
	switch expression.MustParse(s.text).Block {
	case expression.TableBlock:
		require.NotNil(t, arg, "example %q has no table", step.Text)
		require.NotNil(t, arg.DataTable, "example %q has no table", step.Text)
		in = append(in, reflect.ValueOf(arg.DataTable))
	case expression.DocStringBlock:
		require.NotNil(t, arg, "example %q has no doc string", step.Text)
		require.NotNil(t, arg.DocString, "example %q has no doc string", step.Text)
		in = append(in, reflect.ValueOf(arg.DocString))
	default:
		require.Nil(t, arg, "example %q has a block its sentence does not take", step.Text)
	}
	out := reflect.ValueOf(stepFunc).Call(in)
	err, _ := out[len(out)-1].Interface().(error)
	return err
}
