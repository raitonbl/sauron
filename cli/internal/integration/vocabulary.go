package integration

import (
	"context"
	"fmt"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/plugin-sdk/step"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"
)

type keyword string

const (
	keywordGiven keyword = "Given"
	keywordWhen  keyword = "When"
	keywordThen  keyword = "Then"
)

// Only Sauron binds sentences; the providers implement the methods of
// integration/service and never see the vocabulary.
type sentence struct {
	text        string
	keyword     keyword
	description string
	// example is written as in a scenario without its keyword; a block follows on the
	// next lines, indented by two spaces.
	example           string
	table             []step.Column
	gitOnly           bool
	mergeRequestStart bool
	// bind is a closure when the sentence only maps its arguments to the method's.
	bind func(Scope) runtime.Invoker
}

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

type coreSource struct{}

func (cs coreSource) Definitions(_ context.Context, types runtime.Types) ([]Definition, error) {
	columns := cs.columnTypes()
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
			Source: sourceCore, Declaration: d, Bind: s.bind,
			gitOnly: s.gitOnly, mergeRequestStart: s.mergeRequestStart,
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

func (coreSource) columnTypes() map[string]string {
	return map[string]string{"start": "enum:" + strings.Join(enumOf(service.StartModes), ","), "status": "status", "entry": "glob", "size": "size"}
}

// A table that is not valid fails the step before the method runs. A {status} needs no
// decoder: service.Status unmarshals from text.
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

// gitEngine is s's engine as a GitEngine; Catalog.Bind binds a Git-only sentence only
// to an engine that is one.
func gitEngine(s Scope) service.GitEngine {
	g, _ := s.Driver.(service.GitEngine)
	return g
}

// Nil on an engine that is none: Catalog.Bind binds the start on a merge request only
// to an engine that is one.
func mergeRequestStarter(s Scope) service.MergeRequestStarter {
	m, _ := s.Driver.(service.MergeRequestStarter)
	return m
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

func enumOf[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}

func omit0[T any](action func(context.Context, T) (context.Context, error)) func(context.Context) (context.Context, error) {
	return func(ctx context.Context) (context.Context, error) {
		var zero T
		return action(ctx, zero)
	}
}

func omit1[A, T any](action func(context.Context, A, T) (context.Context, error)) func(context.Context, A) (context.Context, error) {
	return func(ctx context.Context, a A) (context.Context, error) {
		var zero T
		return action(ctx, a, zero)
	}
}

func omit2[A, B, T any](action func(context.Context, A, B, T) (context.Context, error)) func(context.Context, A, B) (context.Context, error) {
	return func(ctx context.Context, a A, b B) (context.Context, error) {
		var zero T
		return action(ctx, a, b, zero)
	}
}
