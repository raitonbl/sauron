package service

import (
	"context"
	"hash"
	"io"
	"regexp"
	"time"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

type RepositoryState interface {
	SetGitRef(ref step.GitRef) error
	CommitMessage() string
	// The commit the scenario pushed, recorded before the Git ref that names it.
	SetCommit(sha, url string) error
}

type ScenarioFolder interface {
	Dir() string
}

type EngineState interface {
	// The engine writes the job logs it reads to the folder.
	ScenarioFolder
	GitRef() (step.GitRef, bool)
	SetWorkflow(w step.Workflow) error
}

type CIState interface {
	RepositoryState
	EngineState
}

type FileState interface {
	ScenarioFolder
	GetFile(name string) (string, error)
	// The file at path must be written first.
	SetFile(name, path string) error
}

type ValueState interface {
	Set(key string, value any) error
}

// Each method blocks, as the artifact expectations do, until the run or the job has
// finished, bounded by ctx. One the engine cannot serve returns its unsupported error.
type ArtifactSource interface {
	// The newest one that has not expired.
	WorkflowArtifact(ctx context.Context, name string) (Artifact, error)
	// One per matrix member, never empty.
	JobArtifact(ctx context.Context, job, path string) ([]Artifact, error)
	// The whole archive of each job, one per matrix member, never empty.
	JobArtifacts(ctx context.Context, job string) ([]Artifact, error)
}

type Artifact struct {
	// Identifies the artifact across the scenario, to fetch it once: github:artifact/<id>,
	// gitlab:job/<id> or gitlab:job/<id>/<path>.
	Key string
	// The downloaded file keeps this name: <name>.zip or the path's base name.
	Name string
	// In bytes; 0 when the service does not say.
	Size int64
	// Holds <algorithm>:<hex> when the service publishes one (sha256 only), else "".
	Digest string
	// Called once per attempt, on a w emptied before each; it marks the errors another
	// attempt may not meet with workspace.Retryable.
	Fetch func(ctx context.Context, w io.Writer) error
}

// variables is nil when the sentence has no `with the variables {table}`.
type Engine interface {
	UsingWorkflow(ctx context.Context, workflow step.Glob) (context.Context, error)

	WorkflowIsStartedOnBranch(ctx context.Context, variables []Variable) (context.Context, error)
	WorkflowIsStartedOnCommit(ctx context.Context, variables []Variable) (context.Context, error)
	// It blocks until the job is WAITING, bounded by ctx, and fails at once if the job
	// reaches a final status first.
	UserTriggersJob(ctx context.Context, job string, variables []Variable) (context.Context, error)
	WorkflowStatusShouldBe(ctx context.Context, status Status) error
	WorkflowShouldTakeAtMost(ctx context.Context, limit time.Duration) error
	WorkflowShouldTakeAtLeast(ctx context.Context, limit time.Duration) error
	WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts []string) error

	JobsShouldBe(ctx context.Context, jobs []JobRow) error
	JobsShouldBeExactly(ctx context.Context, jobs []JobRow) error

	JobShouldExist(ctx context.Context, job string) error
	NoJobShouldExist(ctx context.Context, job string) error
	JobStatusShouldBe(ctx context.Context, job string, status Status) error
	JobShouldTakeAtMost(ctx context.Context, job string, limit time.Duration) error
	JobShouldTakeAtLeast(ctx context.Context, job string, limit time.Duration) error
	JobLogShouldContain(ctx context.Context, job, text string) error
	JobLogShouldNotContain(ctx context.Context, job, text string) error
	JobLogShouldMatch(ctx context.Context, job string, re *regexp.Regexp) error
	JobLogShouldNotMatch(ctx context.Context, job string, re *regexp.Regexp) error
	JobShouldHaveTheArtifacts(ctx context.Context, job string, artifacts []string) error
}

type GitEngine interface {
	Engine

	// Changes the project's CI settings, which every run of the project reads, not only the
	// scenario's; the cleanup restores or deletes each variable.
	ProjectHasVariables(ctx context.Context, variables []Variable) (context.Context, error)
	// A workflow appears on the last Git event before ctx is done.
	WorkflowShouldBeTriggered(ctx context.Context) error
	// No workflow appears on the last Git event before ctx is done.
	NoWorkflowShouldBeTriggered(ctx context.Context) error
}

// GitHub's own CI has none: a pull request run starts only on a pull request event.
type MergeRequestStarter interface {
	WorkflowIsStartedOnMergeRequest(ctx context.Context) (context.Context, error)
}

// At most one of Branch, NewBranch and NewBranchMatching; with none, the branch is the
// source branch of the merge request MergeRequestIsOpen names. A new branch is created
// lazily, by the commit or the merge request that needs it, so a scenario that fails
// before its action leaves no branch behind. Each action writes its GitRef to the
// scenario's State, where the engine reads it.
type Repository interface {
	Project(ctx context.Context, project string) (context.Context, error)

	MergeRequestIsOpen(ctx context.Context, id int) (context.Context, error)
	// An existing branch, used in place: its commits stay in its history and it is never
	// deleted.
	Branch(ctx context.Context, branch string) (context.Context, error)
	NewBranch(ctx context.Context, name, base string) (context.Context, error)
	NewBranchMatching(ctx context.Context, glob step.Glob, base string) (context.Context, error)

	// Staging reads the files it changes from the working branch, or from its base for a
	// new branch: name the branch first.

	FileIsStagedWith(ctx context.Context, path string, content step.DocString) (context.Context, error)
	// An empty path is the ecosystem's root manifest.
	VersionIsStaged(ctx context.Context, eco ManifestEcosystem, path, version string) (context.Context, error)

	CommitIsPushed(ctx context.Context) (context.Context, error)
	MergeRequestIsOpenedInto(ctx context.Context, into string) (context.Context, error)
}

type ManifestEcosystem string

const (
	ManifestEcosystemNPM         ManifestEcosystem = "npm"
	ManifestEcosystemMaven       ManifestEcosystem = "maven"
	ManifestEcosystemGo          ManifestEcosystem = "go"
	ManifestEcosystemGoToolchain ManifestEcosystem = "go toolchain"
)

// Every run, a container's included, replaces the last result. A run fails only when its
// program cannot start, an output stream exceeds execution.commands.max_output or the
// scenario ends; its exit code is for the assertions, which fail when nothing has run yet.
type Commands interface {
	FileIsRun(ctx context.Context, file string, args []string) (context.Context, error)
	JarIsRun(ctx context.Context, jar string, args []string) (context.Context, error)
	ExitCodeShouldBe(ctx context.Context, code int) error
	OutputShouldContain(ctx context.Context, text string) error
	OutputShouldNotContain(ctx context.Context, text string) error
	OutputShouldMatch(ctx context.Context, re *regexp.Regexp) error
	OutputShouldNotMatch(ctx context.Context, re *regexp.Regexp) error
	ErrorOutputShouldContain(ctx context.Context, text string) error
	ErrorOutputShouldNotContain(ctx context.Context, text string) error
	ErrorOutputShouldMatch(ctx context.Context, re *regexp.Regexp) error
	ErrorOutputShouldNotMatch(ctx context.Context, re *regexp.Regexp) error
}

// Each run pulls the image and passes none of the host's environment; every container
// started is removed when the scenario ends.
type Containers interface {
	ContainerRunsToCompletion(ctx context.Context, alias, image string, args []string) (context.Context, error)
	ContainerStartsInBackground(ctx context.Context, alias, image string) (context.Context, error)
	CommandRunsInContainer(ctx context.Context, alias string, args []string) (context.Context, error)
}

// Env of a Command is NAME=value pairs added to the host's allowlisted variables.
type Command struct {
	Path string
	Args []string
	Dir  string
	Env  []string
}

type CommandResult struct {
	ExitCode       int
	Stdout, Stderr []byte
}

type Downloader interface {
	FileIsDownloaded(ctx context.Context, url, alias string, headers []Header) (context.Context, error)
	FileIsDownloadedAgain(ctx context.Context, url, alias string, headers []Header) (context.Context, error)
}

type Checksums interface {
	// The digest is hex, in any case.
	FileShouldHaveChecksum(ctx context.Context, file string, alg Algorithm, digest string) error
	// The checksum file gives the digest for the file's original name, and its length the
	// algorithm.
	FileShouldMatchChecksumFile(ctx context.Context, file string, sums FileRef) error
	// The hex digest becomes the value key.
	ChecksumIsSaved(ctx context.Context, alg Algorithm, file, key string) (context.Context, error)
}

// An archive is zip or one of its family (jar, war, ear, apk), or tar, plain or
// compressed. Directory entries are ignored; an archive with an entry that leaves it, a
// symbolic link, a hard link, a device or a named pipe is refused.
type Archives interface {
	ArchiveShouldContainEntry(ctx context.Context, archive, entry string) error
	ArchiveShouldNotContainEntry(ctx context.Context, archive, entry string) error
	// Each row matches at least one file entry.
	ArchiveShouldContain(ctx context.Context, archive string, entries []EntryRow) error
	ArchiveShouldContainExactly(ctx context.Context, archive string, entries []EntryRow) error
	// No row matches any file entry.
	ArchiveShouldNotContain(ctx context.Context, archive string, entries []EntryRow) error
	ArchiveEntryShouldContain(ctx context.Context, archive, entry, text string) error
	ArchiveEntryShouldNotContain(ctx context.Context, archive, entry, text string) error
	ArchiveEntryShouldMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error
	ArchiveEntryShouldNotMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error
	// The entry's UTF-8 content becomes the value key.
	ArchiveEntryIsSaved(ctx context.Context, archive, entry, key string) (context.Context, error)
	ArchiveEntryIsExtracted(ctx context.Context, archive, entry, alias string) (context.Context, error)
	// Downloading it as FileIsDownloaded does.
	DownloadedArchiveShouldContain(ctx context.Context, url, alias string, entries []EntryRow) error
	DownloadedArchiveShouldContainExactly(ctx context.Context, url, alias string, entries []EntryRow) error
}

// A table check of a job that names several matrix members checks each; a download or a
// checksum needs exactly one.
type Artifacts interface {
	WorkflowArtifactIsDownloaded(ctx context.Context, name, alias string) (context.Context, error)
	WorkflowArtifactIsDownloadedAgain(ctx context.Context, name, alias string) (context.Context, error)
	WorkflowArtifactShouldContain(ctx context.Context, name string, entries []EntryRow) error
	WorkflowArtifactShouldContainExactly(ctx context.Context, name string, entries []EntryRow) error
	WorkflowArtifactShouldNotContain(ctx context.Context, name string, entries []EntryRow) error
	WorkflowArtifactShouldHaveChecksum(ctx context.Context, name string, alg Algorithm, digest string) error
	WorkflowArtifactShouldMatchChecksumFile(ctx context.Context, name string, sums FileRef) error

	JobArtifactIsDownloaded(ctx context.Context, job, path, alias string) (context.Context, error)
	JobArtifactIsDownloadedAgain(ctx context.Context, job, path, alias string) (context.Context, error)
	JobArtifactsAreDownloaded(ctx context.Context, job, alias string) (context.Context, error)
	JobArtifactsAreDownloadedAgain(ctx context.Context, job, alias string) (context.Context, error)
	JobArtifactShouldContain(ctx context.Context, job, path string, entries []EntryRow) error
	JobArtifactShouldContainExactly(ctx context.Context, job, path string, entries []EntryRow) error
	JobArtifactShouldNotContain(ctx context.Context, job, path string, entries []EntryRow) error
	JobArtifactsShouldContain(ctx context.Context, job string, entries []EntryRow) error
	JobArtifactsShouldContainExactly(ctx context.Context, job string, entries []EntryRow) error
	JobArtifactsShouldNotContain(ctx context.Context, job string, entries []EntryRow) error
	JobArtifactShouldHaveChecksum(ctx context.Context, job, path string, alg Algorithm, digest string) error
	JobArtifactShouldMatchChecksumFile(ctx context.Context, job, path string, sums FileRef) error
	// Sums is another file of the same job's artifacts.
	JobArtifactShouldMatchChecksumArtifact(ctx context.Context, job, path, sums string) error
}

type Files interface {
	FileShouldContain(ctx context.Context, file, text string) error
	FileShouldNotContain(ctx context.Context, file, text string) error
	FileShouldMatch(ctx context.Context, file string, re *regexp.Regexp) error
	FileShouldNotMatch(ctx context.Context, file string, re *regexp.Regexp) error
}

// Never carries a credential.
type Header struct {
	Name, Value string
}

// A coordinate is exact: groupId:artifactId[:extension[:classifier]]:version for Maven,
// name@version for npm.
type Packages interface {
	// It waits while the registry answers not found, up to registries.<eco>.pull_wait.
	PackageShouldExist(ctx context.Context, eco PackageEcosystem, coordinate string) error
	// Checked once.
	PackageShouldNotExist(ctx context.Context, eco PackageEcosystem, coordinate string) error
	// It waits as PackageShouldExist does; the file is verified against the registry's
	// checksum.
	PackageIsDownloaded(ctx context.Context, eco PackageEcosystem, coordinate, alias string) (context.Context, error)
}

// Only the manifest and the config are read, with no daemon. A reference with neither a
// tag nor a digest is refused.
type Images interface {
	// It waits while the registry answers not found, up to registries.container.pull_wait.
	ImageShouldExist(ctx context.Context, image string) error
	// Checked once.
	ImageShouldNotExist(ctx context.Context, image string) error
	// Read from the config of registries.container.platform.
	ImageShouldHaveLabels(ctx context.Context, image string, labels []Label) error
	// Both references have the same digest.
	ImageShouldBeImage(ctx context.Context, image, other string) error
	// The digest as published, an index's for a multi-arch tag.
	ImageDigestIsSaved(ctx context.Context, image, key string) (context.Context, error)
}

type Label struct {
	Name, Value string
}

type ResolvedPackage struct {
	URL  string
	Name string
	// The Authorization header value the registry's host file gives for URL, such as ~/.npmrc's
	// token; "" when http.servers holds the credentials, or none do.
	Authorization string
	// Starts the integrity check of one attempt: the bytes fetched from URL are written to the
	// hash, whose sum must be want. nil checks nothing.
	Verify func() (h hash.Hash, want []byte)
}

type Variable struct {
	Name, Value string
}

// An empty cell of a JobRow is the zero value and is not checked.
type JobRow struct {
	Name      string
	RunsAfter []string
	Stage     string
	Start     StartMode
	Status    Status
}

// A nil Size and an empty SHA256 are not checked.
type EntryRow struct {
	Glob   step.Glob
	Size   *step.Size
	SHA256 string
}
