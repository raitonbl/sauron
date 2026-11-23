package integration

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	gherkin "github.com/cucumber/gherkin/go/v42"
	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	builtinmock "github.com/delfimarime/sauron/cli/internal/integration/builtin/mock"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
	"github.com/delfimarime/sauron/plugin-sdk/step"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

var (
	typeOfRepository = reflect.TypeFor[service.Repository]()
	typeOfEngine     = reflect.TypeFor[service.Engine]()
	typeOfGitEngine  = reflect.TypeFor[service.GitEngine]()
	typeOfDownloader = reflect.TypeFor[service.Downloader]()
	typeOfChecksum   = reflect.TypeFor[service.Checksum]()
	typeOfArchive    = reflect.TypeFor[service.Archive]()
	typeOfArtifacts  = reflect.TypeFor[service.Artifacts]()
	typeOfPackages   = reflect.TypeFor[service.Packages]()
	typeOfFiles      = reflect.TypeFor[service.Files]()
	typeOfImages     = reflect.TypeFor[service.Images]()
	typeOfRuns       = reflect.TypeFor[service.Runs]()
	typeOfContainers = reflect.TypeFor[service.Containers]()
)

// contractTypes are every contract whose methods the vocabulary binds.
var contractTypes = []reflect.Type{
	typeOfRepository, typeOfEngine, typeOfGitEngine, typeOfDownloader, typeOfChecksum, typeOfArchive, typeOfArtifacts,
	typeOfPackages, typeOfFiles, typeOfImages, typeOfRuns, typeOfContainers,
}

// globOf is s as a step.Glob, which it must be.
func globOf(s string) step.Glob {
	g, err := step.ParseGlob(s)
	if err != nil {
		panic(err)
	}
	return g
}

// regexp is the regular expression godog binds for s, which declares with the
// built-in types alone, as every core sentence must.
func (s sentence) regexp() string {
	types, err := runtime.NewTypes(nil)
	if err != nil {
		panic(err)
	}
	d, err := runtime.Declare(expression.MustParse(s.text), types)
	if err != nil {
		panic(err)
	}
	return d.Regexp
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

	headersTable = [][]string{{"header", "value"}, {"Accept", "application/zip"}}
	entriesTable = [][]string{{"entry", "size", "sha256"}, {"bin/*", "1KiB", strings.Repeat("AB", 32)}}
	labelsTable  = [][]string{{"label", "value"}, {"org.opencontainers.image.version", "1.4.0"}}

	variables = []service.Variable{{Name: "TARGET", Value: "staging"}}
	jobRows   = []service.JobRow{{Name: "deploy", RunsAfter: []string{"lint", "test"}, Start: service.StartManual, Status: service.StatusWaiting}}
	headers   = []service.Header{{Name: "Accept", Value: "application/zip"}}
	entries   = []service.Entry{{Glob: globOf("bin/*"), Size: sizeOf("1KiB"), SHA256: strings.Repeat("ab", 32)}}
	labels    = []service.Label{{Name: "org.opencontainers.image.version", Value: "1.4.0"}}
)

// sizeOf is s as a step.Size, which it must be.
func sizeOf(s string) *step.Size {
	size, err := step.ParseSize(s)
	if err != nil {
		panic(err)
	}
	return &size
}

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
	{sentenceFileIsDownloaded, typeOfDownloader, "FileIsDownloaded", []any{urlSample(1), "v2", []service.Header(nil)}, nil},
	{sentenceFileIsDownloadedWithHeaders, typeOfDownloader, "FileIsDownloaded", []any{urlSample(1), "v2", headers}, headersTable},
	{sentenceFileIsDownloadedAgain, typeOfDownloader, "FileIsDownloadedAgain", []any{urlSample(1), "v2", []service.Header(nil)}, nil},
	{sentenceFileIsDownloadedAgainWithHeaders, typeOfDownloader, "FileIsDownloadedAgain", []any{urlSample(1), "v2", headers}, headersTable},
	{sentenceFileShouldHaveChecksum, typeOfChecksum, "FileShouldHaveChecksum", []any{"v1", service.AlgorithmMD5, "v3"}, nil},
	{sentenceFileShouldMatchChecksumFile, typeOfChecksum, "FileShouldMatchChecksumFile", []any{"v1", service.FileRef{Alias: "v2"}}, nil},
	{sentenceChecksumIsSaved, typeOfChecksum, "ChecksumIsSaved", []any{service.AlgorithmMD5, "v2", "v3"}, nil},
	{sentenceArchiveShouldContainEntry, typeOfArchive, "ArchiveShouldContainEntry", []any{"v1", "v2"}, nil},
	{sentenceArchiveShouldNotContainEntry, typeOfArchive, "ArchiveShouldNotContainEntry", []any{"v1", "v2"}, nil},
	{sentenceArchiveShouldContain, typeOfArchive, "ArchiveShouldContain", []any{"v1", entries}, entriesTable},
	{sentenceArchiveShouldContainExactly, typeOfArchive, "ArchiveShouldContainExactly", []any{"v1", entries}, entriesTable},
	{sentenceArchiveShouldNotContain, typeOfArchive, "ArchiveShouldNotContain", []any{"v1", entries}, entriesTable},
	{sentenceArchiveEntryShouldContain, typeOfArchive, "ArchiveEntryShouldContain", []any{"v1", "v2", "v3"}, nil},
	{sentenceArchiveEntryShouldNotContain, typeOfArchive, "ArchiveEntryShouldNotContain", []any{"v1", "v2", "v3"}, nil},
	{sentenceArchiveEntryShouldMatch, typeOfArchive, "ArchiveEntryShouldMatch", []any{"v1", "v2", regexp.MustCompile("v3")}, nil},
	{sentenceArchiveEntryShouldNotMatch, typeOfArchive, "ArchiveEntryShouldNotMatch", []any{"v1", "v2", regexp.MustCompile("v3")}, nil},
	{sentenceArchiveEntryIsSaved, typeOfArchive, "ArchiveEntryIsSaved", []any{"v1", "v2", "v3"}, nil},
	{sentenceArchiveEntryIsExtracted, typeOfArchive, "ArchiveEntryIsExtracted", []any{"v1", "v2", "v3"}, nil},
	{sentenceDownloadedArchiveShouldContain, typeOfArchive, "DownloadedArchiveShouldContain", []any{urlSample(1), "v2", entries}, entriesTable},
	{sentenceDownloadedArchiveShouldContainExactly, typeOfArchive, "DownloadedArchiveShouldContainExactly", []any{urlSample(1), "v2", entries}, entriesTable},
	{sentenceWorkflowArtifactIsDownloaded, typeOfArtifacts, "WorkflowArtifactIsDownloaded", []any{"v1", "v2"}, nil},
	{sentenceWorkflowArtifactIsDownloadedAgain, typeOfArtifacts, "WorkflowArtifactIsDownloadedAgain", []any{"v1", "v2"}, nil},
	{sentenceWorkflowArtifactShouldContain, typeOfArtifacts, "WorkflowArtifactShouldContain", []any{"v1", entries}, entriesTable},
	{sentenceWorkflowArtifactShouldContainExactly, typeOfArtifacts, "WorkflowArtifactShouldContainExactly", []any{"v1", entries}, entriesTable},
	{sentenceWorkflowArtifactShouldNotContain, typeOfArtifacts, "WorkflowArtifactShouldNotContain", []any{"v1", entries}, entriesTable},
	{sentenceWorkflowArtifactShouldHaveChecksum, typeOfArtifacts, "WorkflowArtifactShouldHaveChecksum", []any{"v1", service.AlgorithmMD5, "v3"}, nil},
	{sentenceWorkflowArtifactShouldMatchChecksumFile, typeOfArtifacts, "WorkflowArtifactShouldMatchChecksumFile", []any{"v1", service.FileRef{Alias: "v2"}}, nil},
	{sentenceJobArtifactIsDownloaded, typeOfArtifacts, "JobArtifactIsDownloaded", []any{"v1", "v2", "v3"}, nil},
	{sentenceJobArtifactIsDownloadedAgain, typeOfArtifacts, "JobArtifactIsDownloadedAgain", []any{"v1", "v2", "v3"}, nil},
	{sentenceJobArtifactsAreDownloaded, typeOfArtifacts, "JobArtifactsAreDownloaded", []any{"v1", "v2"}, nil},
	{sentenceJobArtifactsAreDownloadedAgain, typeOfArtifacts, "JobArtifactsAreDownloadedAgain", []any{"v1", "v2"}, nil},
	{sentenceJobArtifactShouldContain, typeOfArtifacts, "JobArtifactShouldContain", []any{"v1", "v2", entries}, entriesTable},
	{sentenceJobArtifactShouldContainExactly, typeOfArtifacts, "JobArtifactShouldContainExactly", []any{"v1", "v2", entries}, entriesTable},
	{sentenceJobArtifactShouldNotContain, typeOfArtifacts, "JobArtifactShouldNotContain", []any{"v1", "v2", entries}, entriesTable},
	{sentenceJobArtifactsShouldContain, typeOfArtifacts, "JobArtifactsShouldContain", []any{"v1", entries}, entriesTable},
	{sentenceJobArtifactsShouldContainExactly, typeOfArtifacts, "JobArtifactsShouldContainExactly", []any{"v1", entries}, entriesTable},
	{sentenceJobArtifactsShouldNotContain, typeOfArtifacts, "JobArtifactsShouldNotContain", []any{"v1", entries}, entriesTable},
	{sentenceJobArtifactShouldHaveChecksum, typeOfArtifacts, "JobArtifactShouldHaveChecksum", []any{"v1", "v2", service.AlgorithmMD5, "v4"}, nil},
	{sentenceJobArtifactShouldMatchChecksumFile, typeOfArtifacts, "JobArtifactShouldMatchChecksumFile", []any{"v1", "v2", service.FileRef{Alias: "v3"}}, nil},
	{sentenceJobArtifactShouldMatchChecksumArtifact, typeOfArtifacts, "JobArtifactShouldMatchChecksumArtifact", []any{"v1", "v2", "v3"}, nil},
	{sentencePackageShouldExist, typeOfPackages, "PackageShouldExist", []any{service.EcosystemMaven, "v2"}, nil},
	{sentenceNoPackageShouldExist, typeOfPackages, "PackageShouldNotExist", []any{service.EcosystemMaven, "v2"}, nil},
	{sentencePackageIsDownloaded, typeOfPackages, "PackageIsDownloaded", []any{service.EcosystemMaven, "v2", "v3"}, nil},
	{sentenceFileShouldContain, typeOfFiles, "FileShouldContain", []any{"v1", "v2"}, nil},
	{sentenceFileShouldNotContain, typeOfFiles, "FileShouldNotContain", []any{"v1", "v2"}, nil},
	{sentenceFileShouldMatch, typeOfFiles, "FileShouldMatch", []any{"v1", regexp.MustCompile("v2")}, nil},
	{sentenceFileShouldNotMatch, typeOfFiles, "FileShouldNotMatch", []any{"v1", regexp.MustCompile("v2")}, nil},
	{sentenceImageShouldExist, typeOfImages, "ImageShouldExist", []any{"v1"}, nil},
	{sentenceNoImageShouldExist, typeOfImages, "ImageShouldNotExist", []any{"v1"}, nil},
	{sentenceImageShouldHaveLabels, typeOfImages, "ImageShouldHaveLabels", []any{"v1", labels}, labelsTable},
	{sentenceImageShouldBeImage, typeOfImages, "ImageShouldBeImage", []any{"v1", "v2"}, nil},
	{sentenceImageDigestIsSaved, typeOfImages, "ImageDigestIsSaved", []any{"v1", "v2"}, nil},
	{sentenceFileIsRun, typeOfRuns, "FileIsRun", []any{"v1", []string(nil)}, nil},
	{sentenceFileIsRunWithArguments, typeOfRuns, "FileIsRun", []any{"v1", []string{"v2"}}, nil},
	{sentenceJarIsRun, typeOfRuns, "JarIsRun", []any{"v1", []string(nil)}, nil},
	{sentenceJarIsRunWithArguments, typeOfRuns, "JarIsRun", []any{"v1", []string{"v2"}}, nil},
	{sentenceExitCodeShouldBe, typeOfRuns, "ExitCodeShouldBe", []any{1}, nil},
	{sentenceOutputShouldContain, typeOfRuns, "OutputShouldContain", []any{"v1"}, nil},
	{sentenceOutputShouldNotContain, typeOfRuns, "OutputShouldNotContain", []any{"v1"}, nil},
	{sentenceOutputShouldMatch, typeOfRuns, "OutputShouldMatch", []any{regexp.MustCompile("v1")}, nil},
	{sentenceOutputShouldNotMatch, typeOfRuns, "OutputShouldNotMatch", []any{regexp.MustCompile("v1")}, nil},
	{sentenceErrorOutputShouldContain, typeOfRuns, "ErrorOutputShouldContain", []any{"v1"}, nil},
	{sentenceErrorOutputShouldNotContain, typeOfRuns, "ErrorOutputShouldNotContain", []any{"v1"}, nil},
	{sentenceErrorOutputShouldMatch, typeOfRuns, "ErrorOutputShouldMatch", []any{regexp.MustCompile("v1")}, nil},
	{sentenceErrorOutputShouldNotMatch, typeOfRuns, "ErrorOutputShouldNotMatch", []any{regexp.MustCompile("v1")}, nil},
	{sentenceContainerIsRun, typeOfContainers, "ContainerIsRun", []any{"v1", "v2", []string(nil)}, nil},
	{sentenceContainerIsRunWithArguments, typeOfContainers, "ContainerIsRun", []any{"v1", "v2", []string{"v3"}}, nil},
	{sentenceContainerIsStarted, typeOfContainers, "ContainerIsStarted", []any{"v1", "v2"}, nil},
	{sentenceContainerRuns, typeOfContainers, "ContainerRuns", []any{"v1", []string{"v2"}}, nil},
}

// urlSample is the sample of a {url} that is the n-th placeholder of its sentence.
func urlSample(n int) string {
	return fmt.Sprintf("https://files.local/v%d", n)
}

// embeds names the interfaces each contract embeds, whose sentences it inherits.
var embeds = map[reflect.Type][]reflect.Type{
	typeOfGitEngine: {typeOfEngine},
}

func TestSentenceCoversEveryMethod(t *testing.T) {
	for _, api := range contractTypes {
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

func TestCoreRequiresAGitEngineForItsSentences(t *testing.T) {
	for _, tc := range sentenceCases {
		t.Run(tc.sentence.text, func(t *testing.T) {
			// Arrange
			var want Requirement
			if tc.api == typeOfGitEngine {
				want = GitEngine
			}

			// Act
			got := tc.sentence.requires

			// Assert
			assert.Equal(t, want, got)
		})
	}
}

func TestCoreIsEverySentence(t *testing.T) {
	// Arrange
	var want []string
	for _, tc := range sentenceCases {
		want = append(want, tc.sentence.text)
	}

	// Act
	var got []string
	for _, s := range core {
		got = append(got, s.text)
	}

	// Assert
	assert.ElementsMatch(t, want, got)
}

func TestCoreSourceDefinitions(t *testing.T) {
	tests := []struct {
		name string
		text string
		want Definition
	}{
		{
			name: "a sentence without a block",
			text: sentenceJobStatusShouldBe.text,
			want: Definition{
				Keyword: "Then", Text: sentenceJobStatusShouldBe.text,
				Description: sentenceJobStatusShouldBe.description, Example: sentenceJobStatusShouldBe.example, Source: "core",
			},
		},
		{
			name: "a table's columns, each with its type",
			text: sentenceJobsShouldBe.text,
			want: Definition{
				Keyword: "Then", Text: sentenceJobsShouldBe.text,
				Description: sentenceJobsShouldBe.description, Example: sentenceJobsShouldBe.example, Source: "core",
				Columns: []Column{
					{Name: "name", Required: true, Type: "string"},
					{Name: "runs after", Type: "string"},
					{Name: "stage", Type: "string"},
					{Name: "start", Type: "enum:AUTO,MANUAL"},
					{Name: "status", Type: "status"},
				},
			},
		},
		{
			name: "an entries table, its glob and size typed",
			text: sentenceArchiveShouldContain.text,
			want: Definition{
				Keyword: "Then", Text: sentenceArchiveShouldContain.text,
				Description: sentenceArchiveShouldContain.description, Example: sentenceArchiveShouldContain.example, Source: "core",
				Columns: []Column{
					{Name: "entry", Required: true, Type: "glob"},
					{Name: "size", Type: "size"},
					{Name: "sha256", Type: "string"},
				},
			},
		},
		{
			name: "a labels table",
			text: sentenceImageShouldHaveLabels.text,
			want: Definition{
				Keyword: "Then", Text: sentenceImageShouldHaveLabels.text,
				Description: sentenceImageShouldHaveLabels.description, Example: sentenceImageShouldHaveLabels.example, Source: "core",
				Columns: []Column{{Name: "label", Required: true, Type: "string"}, {Name: "value", Type: "string"}},
			},
		},
		{
			name: "a Git-only sentence",
			text: sentenceWorkflowShouldBeTriggered.text,
			want: Definition{
				Keyword: "Then", Text: sentenceWorkflowShouldBeTriggered.text,
				Description: sentenceWorkflowShouldBeTriggered.description, Example: sentenceWorkflowShouldBeTriggered.example, Source: "core",
				Requires: GitEngine,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			types, err := runtime.NewTypes(nil)
			require.NoError(t, err)

			// Act
			got, err := coreSource{}.Definitions(t.Context(), types)

			// Assert
			require.NoError(t, err)
			i := slices.IndexFunc(got, func(d Definition) bool { return d.Text == tt.text })
			require.GreaterOrEqual(t, i, 0)
			d := got[i]
			assert.Equal(t, expression.MustParse(tt.text), d.Declaration.Expression)
			assert.NotNil(t, d.Bind)
			d.Declaration, d.Bind = runtime.Declaration{}, nil
			assert.Equal(t, tt.want, d)
		})
	}
}

// TestSentenceTablesAreTheDecoders checks a sentence declares columns exactly when it
// takes a table, and that its test table's header has only those columns.
func TestSentenceTablesAreTheDecoders(t *testing.T) {
	for _, tc := range sentenceCases {
		t.Run(tc.sentence.text, func(t *testing.T) {
			// Arrange
			block := expression.MustParse(tc.sentence.text).Block

			// Act
			var names []string
			for _, c := range tc.sentence.table {
				names = append(names, c.Name)
			}

			// Assert
			assert.Equal(t, block == expression.TableBlock, len(names) > 0)
			if tc.table != nil {
				assert.Subset(t, names, tc.table[0])
			}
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
		{"an npm package", sentencePackageShouldExist, `the npm package "@acme/ui@2.0.0" should exist`, []string{"npm", "@acme/ui@2.0.0"}},
		{"arguments in brackets", sentenceFileIsRunWithArguments, `file "cli" is run with the arguments ["--version", "-v"]`, []string{"cli", `"--version", "-v"`}},
		{"a command in brackets", sentenceContainerRuns, `container "db" runs ["pg_isready", "-U", "postgres"]`, []string{"db", `"pg_isready", "-U", "postgres"`}},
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
		{"an archive check is not an entry check", sentenceArchiveShouldContainEntry, `archive "app" entry "VERSION" should contain "1.4.0"`},
		{"a positive archive check is not negated", sentenceArchiveShouldContainEntry, `archive "app" should not contain ".env"`},
		{"a download is not a download again", sentenceFileIsDownloaded, `the file "https://files.local/a.zip" is downloaded again as "a"`},
		{"a download without headers takes no table", sentenceFileIsDownloaded, `the file "https://files.local/a.zip" is downloaded as "a" with the headers:`},
		{"an algorithm Sauron does not have", sentenceFileShouldHaveChecksum, `file "app" should have the crc32 checksum "cbf43926"`},
		{"a job artifact is not the job's artifacts", sentenceJobArtifactsShouldContain, `job "build" artifact "dist/app.zip" should contain:`},
		{"an ecosystem with no package registry", sentencePackageShouldExist, `the go package "golang.org/x/mod@v0.20.0" should exist`},
		{"arguments outside brackets", sentenceFileIsRunWithArguments, `file "cli" is run with the arguments "--version"`},
		{"a run without arguments takes none", sentenceFileIsRun, `file "cli" is run with the arguments ["--version"]`},
		{"a container's command needs brackets", sentenceContainerRuns, `container "db" runs "pg_isready"`},
		{"the output is not the error output", sentenceOutputShouldContain, `the error output should contain "WARN"`},
		{"a file check is not a checksum file check", sentenceFileShouldMatch, `file "app" should match the checksum file "sums"`},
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
			scope, mocks := scopeOf(true)
			steps := recorder{}
			bindErr := loaded(t, gitCI, coreSource{}).Bind(steps, runtime.NewBinder(nil, decoders()...), scope)

			// Act
			pickle := exampleStep(t, s)
			err := callExample(t, s, steps[s.regexp()], pickle)

			// Assert
			require.NoError(t, bindErr, "every method fits its sentence")
			assert.Contains(t, []keyword{keywordGiven, keywordWhen, keywordThen}, s.keyword)
			assert.NotEmpty(t, s.description)
			require.NoError(t, err)
			if assert.Len(t, mocks[tc.api].Calls, 1) {
				assert.Equal(t, tc.method, mocks[tc.api].Calls[0].Method)
			}
		})
	}
}

// TestSentenceExampleAliasIsAKey: a file downloaded, extracted or saved as an alias is a
// key of the State, so an example a user copies must give a key the State accepts. A
// version staged as a string is no key.
func TestSentenceExampleAliasIsAKey(t *testing.T) {
	alias := regexp.MustCompile(`(?:downloaded|extracted|saved) (?:again )?as "\{string\}"`)
	for _, s := range core {
		at := alias.FindAllStringIndex(s.text, -1)
		if at == nil {
			continue
		}
		t.Run(s.text, func(t *testing.T) {
			// Arrange
			captures := regexp.MustCompile(s.regexp()).FindStringSubmatch(exampleStep(t, s).Text)
			require.NotNil(t, captures, "example %q", s.example)

			for _, a := range at {
				// Act
				key := captures[strings.Count(s.text[:a[1]], "{")]

				// Assert
				assert.NoError(t, step.CheckKey(key), "example %q", s.example)
			}
		})
	}
}

// pluginSentences are plugin sentences beside the core ones, each with its example.
var pluginSentences = []struct{ text, example string }{
	{`the release "{string}" should exist`, `the release "v1.4.0" should exist`},
	{`the package {string} should have version "{string}"`, `the package lodash should have version "4.17.21"`},
	{`job "{string}" should run on {replicas} runners`, `job "build" should run on {{ .Values.n }} runners`},
	{`the service "{[]string}" should be up`, `the service "api", "web" should be up`},
}

func TestSentenceExampleMatchesOneSentence(t *testing.T) {
	types := typesOf(t, config.Configuration{Types: replicas})
	definitions, err := coreSource{}.Definitions(t.Context(), types)
	require.NoError(t, err)
	for _, p := range pluginSentences {
		d := declared(t, types, "plugin", nil, p.text)[0]
		d.Example = p.example
		definitions = append(definitions, d)
	}
	for _, d := range definitions {
		t.Run(d.Text, func(t *testing.T) {
			// Arrange
			text := exampleStep(t, sentence{keyword: keyword(d.Keyword), example: d.Example}).Text

			// Act
			var matched []string
			for _, other := range definitions {
				if regexp.MustCompile(other.Declaration.Regexp).MatchString(text) {
					matched = append(matched, other.Text)
				}
			}

			// Assert
			assert.Equal(t, []string{d.Text}, matched, "example %q", text)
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

// recorder is a StepRegistry that keeps the step function of every sentence.
type recorder map[string]any

func (r recorder) Step(expr, stepFunc any) {
	r[expr.(string)] = stepFunc //nolint:forcetypeassert // the binders pass strings
}

// expectEvery lets m answer every method of api.
func expectEvery(m *mock.Mock, api reflect.Type) {
	for method := range api.Methods() {
		args := make([]any, method.Type.NumIn())
		for i := range args {
			args[i] = mock.Anything
		}
		call := m.On(method.Name, args...)
		if method.Type.NumOut() == 2 {
			call.Return(nil, nil)
		} else {
			call.Return(nil)
		}
	}
}

// samples are a valid text of each placeholder the grammar uses but the textual ones,
// whose sample is v<n> for the n-th placeholder, so each argument can be told apart.
var samples = map[string]string{"int": "1", "status": "SUCCEEDED", "duration": "1m"}

// call calls stepFunc, bound to tc's sentence, with t's ctx, a sample of each
// placeholder and tc's table, and returns its error.
func call(t *testing.T, tc sentenceCase, stepFunc any) error {
	t.Helper()
	typ := reflect.TypeOf(stepFunc)
	in := []reflect.Value{reflect.ValueOf(t.Context())}
	for i, p := range expression.MustParse(tc.sentence.text).Parameters {
		sample, ok := samples[p.Type]
		switch p.Type {
		case "string", "glob", "regexp":
			sample, ok = fmt.Sprintf("v%d", i+1), true
		case "url":
			sample, ok = urlSample(i+1), true
		case "[]string":
			sample, ok = fmt.Sprintf(`"v%d"`, i+1), true
		case "enum":
			sample, ok = p.Choices[0], true
		}
		require.True(t, ok, "no sample of {%s}", p.Name)
		in = append(in, reflect.ValueOf(sample))
	}
	if tc.table != nil {
		in = append(in, reflect.ValueOf(godogTable(tc.table)))
	}
	for i := len(in); i < typ.NumIn(); i++ {
		in = append(in, reflect.Zero(typ.In(i)))
	}
	out := reflect.ValueOf(stepFunc).Call(in)
	err, _ := out[len(out)-1].Interface().(error)
	return err
}

// scopeOf returns a scope whose driver (a GitEngine when git) and tools answer every
// method, and the mock that answers each contract's methods.
func scopeOf(git bool) (Scope, map[reflect.Type]*mock.Mock) {
	repository := &servicemock.MockBasedRepository{}
	expectEvery(&repository.Mock, typeOfRepository)
	tools := &builtinmock.MockBasedToolkit{}
	expectEvery(&tools.MockBasedDownloader.Mock, typeOfDownloader)
	expectEvery(&tools.MockBasedChecksum.Mock, typeOfChecksum)
	expectEvery(&tools.MockBasedArchive.Mock, typeOfArchive)
	expectEvery(&tools.MockBasedArtifacts.Mock, typeOfArtifacts)
	expectEvery(&tools.MockBasedPackages.Mock, typeOfPackages)
	expectEvery(&tools.MockBasedFiles.Mock, typeOfFiles)
	expectEvery(&tools.MockBasedImages.Mock, typeOfImages)
	expectEvery(&tools.MockBasedRuns.Mock, typeOfRuns)
	expectEvery(&tools.MockBasedContainers.Mock, typeOfContainers)
	mocks := map[reflect.Type]*mock.Mock{
		typeOfRepository: &repository.Mock,
		typeOfDownloader: &tools.MockBasedDownloader.Mock,
		typeOfChecksum:   &tools.MockBasedChecksum.Mock,
		typeOfArchive:    &tools.MockBasedArchive.Mock,
		typeOfArtifacts:  &tools.MockBasedArtifacts.Mock,
		typeOfPackages:   &tools.MockBasedPackages.Mock,
		typeOfFiles:      &tools.MockBasedFiles.Mock,
		typeOfImages:     &tools.MockBasedImages.Mock,
		typeOfRuns:       &tools.MockBasedRuns.Mock,
		typeOfContainers: &tools.MockBasedContainers.Mock,
	}
	if !git {
		e := &servicemock.MockBasedEngine{}
		expectEvery(&e.Mock, typeOfEngine)
		mocks[typeOfEngine] = &e.Mock
		return Scope{Driver: driverOf(repository, e), Tools: tools}, mocks
	}
	e := &servicemock.MockBasedGitEngine{}
	expectEvery(&e.Mock, typeOfGitEngine)
	mocks[typeOfEngine], mocks[typeOfGitEngine] = &e.Mock, &e.Mock
	return Scope{Driver: driverOf(repository, e), Tools: tools}, mocks
}

// godogTable is rows as godog passes a step's table, the header first.
func godogTable(rows [][]string) *godog.Table {
	t := &godog.Table{}
	for _, r := range rows {
		cells := make([]*messages.PickleTableCell, len(r))
		for i, c := range r {
			cells[i] = &messages.PickleTableCell{Value: c}
		}
		t.Rows = append(t.Rows, &messages.PickleTableRow{Cells: cells})
	}
	return t
}

// assertCalls asserts that calling stepFunc calls tc's method on want with tc's args
// after ctx, and nothing else.
func assertCalls(t *testing.T, tc sentenceCase, stepFunc any, want *mock.Mock, mocks map[reflect.Type]*mock.Mock) {
	t.Helper()
	method := tc.method
	for _, m := range mocks {
		m.Calls = nil
	}
	assert.NoError(t, call(t, tc, stepFunc), method)
	calls := 0
	seen := map[*mock.Mock]bool{}
	for _, m := range mocks {
		if !seen[m] { // the GitEngine mock answers two contracts
			seen[m] = true
			calls += len(m.Calls)
		}
	}
	assert.Equal(t, 1, calls, method)
	if assert.Len(t, want.Calls, 1, method) {
		assert.Equal(t, method, want.Calls[0].Method)
		assert.Equal(t, tc.args, []any(want.Calls[0].Arguments[1:]), method)
	}
}

func TestCoreBinds(t *testing.T) {
	tests := []struct {
		name string
		git  bool
	}{
		{name: "a plain engine"},
		{name: "the repository's CI", git: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			scope, mocks := scopeOf(tt.git)
			steps := recorder{}

			// Act
			err := loaded(t, gitCI, coreSource{}).Bind(steps, runtime.NewBinder(nil, decoders()...), scope)

			// Assert
			require.NoError(t, err)
			want := 0
			for _, tc := range sentenceCases {
				m, ok := mocks[tc.api]
				stepFunc, bound := steps[tc.sentence.regexp()]
				want++
				if !assert.True(t, bound, "%s.%s is not bound", tc.api.Name(), tc.method) {
					continue
				}
				if !ok { // a Git-only sentence on a plain engine
					assert.ErrorIs(t, call(t, tc, stepFunc), ErrNotGitEngine, "%s.%s", tc.api.Name(), tc.method)
					continue
				}
				assertCalls(t, tc, stepFunc, m, mocks)
			}
			assert.Len(t, steps, want, "no sentence beyond the grammar")
		})
	}
}

func TestCoreRejectsBeforeTheMethod(t *testing.T) {
	tests := []struct {
		name     string
		sentence sentence
		args     []any
		wantErr  error
		wantMsg  string
	}{
		{"an unknown workflow status", sentenceWorkflowStatusShouldBe, []any{"DONE"}, service.ErrUnknownStatus, `{status} "DONE": service: unknown status: "DONE"`},
		{"an unknown job status", sentenceJobStatusShouldBe, []any{"build", "DONE"}, service.ErrUnknownStatus, ""},
		{"variables without a name column", sentenceWorkflowIsStartedOnBranchWithVariables, []any{godogTable([][]string{{"key", "value"}})}, step.ErrTable, ""},
		{"artifacts without an artifact column", sentenceWorkflowShouldHaveTheArtifacts, []any{godogTable([][]string{{"name"}, {"report"}})}, step.ErrTable, ""},
		{"a jobs row with an unknown status", sentenceJobsShouldBe, []any{godogTable([][]string{{"name", "status"}, {"build", "DONE"}})}, service.ErrUnknownStatus, ""},
		{"headers without a header column", sentenceFileIsDownloadedWithHeaders, []any{"https://files.local/a.zip", "a", godogTable([][]string{{"name", "value"}, {"Accept", "x"}})}, step.ErrTable, ""},
		{"an entry with a size that is not one", sentenceArchiveShouldContain, []any{"a", godogTable([][]string{{"entry", "size"}, {"bin/*", "big"}})}, step.ErrTable, ""},
		{"an entry with a digest that is not sha256", sentenceArchiveShouldContain, []any{"a", godogTable([][]string{{"entry", "sha256"}, {"bin/*", "abc"}})}, step.ErrTable, ""},
		{"a checksum file URL with credentials", sentenceFileShouldMatchChecksumFile, []any{"a", "https://u:p@files.local/SUMS"}, service.ErrFileRef, ""},
		{"labels without a label column", sentenceImageShouldHaveLabels, []any{"alpine:3", godogTable([][]string{{"name", "value"}, {"a", "b"}})}, step.ErrTable, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			scope, mocks := scopeOf(false)
			steps := recorder{}
			require.NoError(t, loaded(t, argo, coreSource{}).Bind(steps, runtime.NewBinder(nil, decoders()...), scope))
			in := []reflect.Value{reflect.ValueOf(t.Context())}
			for _, a := range tt.args {
				in = append(in, reflect.ValueOf(a))
			}

			// Act
			out := reflect.ValueOf(steps[tt.sentence.regexp()]).Call(in)

			// Assert
			err, _ := out[len(out)-1].Interface().(error)
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
			}
			for api, m := range mocks {
				assert.Empty(t, m.Calls, api.Name())
			}
		})
	}
}
