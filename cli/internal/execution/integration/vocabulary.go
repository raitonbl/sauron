package integration

import (
	"context"
	"fmt"
	"strings"

	"github.com/raitonbl/sauron/plugin-sdk/step"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

type keyword string

const (
	keywordGiven keyword = "Given"
	keywordWhen  keyword = "When"
	keywordThen  keyword = "Then"
)

type sentence struct {
	text        string
	keyword     keyword
	description string
	// Written as in a scenario without its keyword; a block follows on the next lines, indented by
	// two spaces.
	example                  string
	table                    []step.Column
	needsGitEngine           bool
	needsMergeRequestStarter bool
	bind                     func(ScenarioScope) runtime.Invoker
}

var coreSentences = []sentence{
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
	sentenceProjectHasVariables,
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

func (cs coreSource) Definitions(_ context.Context, types runtime.ParameterTypes) ([]SentenceDefinition, error) {
	columns := cs.columnTypes()
	out := make([]SentenceDefinition, 0, len(coreSentences))
	for _, s := range coreSentences {
		e, err := expression.Parse(s.text)
		if err != nil {
			return nil, fmt.Errorf("integration: %w", err)
		}
		d, err := runtime.Declare(e, types)
		if err != nil {
			return nil, fmt.Errorf("integration: %w", err)
		}
		def := SentenceDefinition{
			Keyword: string(s.keyword), Text: s.text, Description: s.description, Example: s.example,
			Source: coreSourceName, Declaration: d, Bind: s.bind,
			needsGitEngine: s.needsGitEngine, needsMergeRequestStarter: s.needsMergeRequestStarter,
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

// A {status} needs no decoder: service.Status unmarshals from text.
func tableDecoders() []runtime.Option {
	return []runtime.Option{
		runtime.WithDecoder(service.ReadVariables),
		runtime.WithDecoder(service.ReadArtifacts),
		runtime.WithDecoder(service.ReadJobRows),
		runtime.WithDecoder(service.ReadEntryRows),
		runtime.WithDecoder(service.ReadHeaders),
		runtime.WithDecoder(service.ReadLabels),
	}
}

// Nil on an engine that is none: SentenceCatalog.Bind binds a Git-only sentence only to one that is.
func gitEngine(s ScenarioScope) service.GitEngine {
	g, _ := s.Driver.(service.GitEngine)
	return g
}

// Nil on an engine that is none, as gitEngine.
func mergeRequestStarter(s ScenarioScope) service.MergeRequestStarter {
	m, _ := s.Driver.(service.MergeRequestStarter)
	return m
}

func rootVersionIsStaged(r service.Repository, eco service.ManifestEcosystem) func(context.Context, string) (context.Context, error) {
	return func(ctx context.Context, version string) (context.Context, error) {
		return r.VersionIsStaged(ctx, eco, "", version)
	}
}

func versionAtPathIsStaged(r service.Repository, eco service.ManifestEcosystem) func(context.Context, string, string) (context.Context, error) {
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

func withoutTrailingArg[T any](action func(context.Context, T) (context.Context, error)) func(context.Context) (context.Context, error) {
	return func(ctx context.Context) (context.Context, error) {
		var zero T
		return action(ctx, zero)
	}
}

func withoutTrailingArgAfter1[A, T any](action func(context.Context, A, T) (context.Context, error)) func(context.Context, A) (context.Context, error) {
	return func(ctx context.Context, a A) (context.Context, error) {
		var zero T
		return action(ctx, a, zero)
	}
}

func withoutTrailingArgAfter2[A, B, T any](action func(context.Context, A, B, T) (context.Context, error)) func(context.Context, A, B) (context.Context, error) {
	return func(ctx context.Context, a A, b B) (context.Context, error) {
		var zero T
		return action(ctx, a, b, zero)
	}
}
