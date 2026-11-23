package service

import (
	"context"
	"errors"
	"fmt"
	"hash"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var (
	// ErrUnknownAlgorithm is returned when a sentence names a checksum algorithm Sauron does not have.
	ErrUnknownAlgorithm = errors.New("service: unknown checksum algorithm")
	// ErrFileRef is returned for a file reference that is neither an alias nor an http(s) URL.
	ErrFileRef = errors.New("service: file reference")
	// ErrNotFound is wrapped by a registry tool when the registry answers that it does not
	// have the package or the image, so a sentence that waits for one tries again.
	ErrNotFound = errors.New("service: not found")
)

// Algorithm is the algorithm of a checksum.
type Algorithm string

const (
	AlgorithmMD5    Algorithm = "md5"
	AlgorithmSHA1   Algorithm = "sha1"
	AlgorithmSHA256 Algorithm = "sha256"
	AlgorithmSHA512 Algorithm = "sha512"
)

// Algorithms are every Algorithm, the weakest first.
var Algorithms = []Algorithm{AlgorithmMD5, AlgorithmSHA1, AlgorithmSHA256, AlgorithmSHA512}

func (a *Algorithm) UnmarshalText(text []byte) error {
	if !slices.Contains(Algorithms, Algorithm(text)) {
		return fmt.Errorf("%w: %q", ErrUnknownAlgorithm, text)
	}
	*a = Algorithm(text)
	return nil
}

// FileRef names a file: the alias of a scenario file, or an http(s) URL, downloaded on
// first use and reused after. Exactly one of its fields is set.
type FileRef struct {
	Alias string
	URL   string
}

// UnmarshalText reads text as a URL when it has a scheme, else as an alias. A URL that
// holds credentials is refused without being quoted.
func (r *FileRef) UnmarshalText(text []byte) error {
	s := string(text)
	if s == "" {
		return fmt.Errorf("%w: neither an alias nor a URL", ErrFileRef)
	}
	if !strings.Contains(s, "://") {
		*r = FileRef{Alias: s}
		return nil
	}
	u, err := url.Parse(s)
	switch {
	case err == nil && u.User != nil:
		return fmt.Errorf("%w: the URL holds credentials: set them in http.servers", ErrFileRef)
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "":
		return fmt.Errorf("%w %q: not an http or https URL", ErrFileRef, s)
	}
	*r = FileRef{URL: s}
	return nil
}

func (r FileRef) String() string {
	if r.URL != "" {
		return r.URL
	}
	return r.Alias
}

// Header is one row of a `with the headers {table}` table: a request header, never a
// credential.
type Header struct {
	Name, Value string
}

// Label is one row of a `should have the labels {table}` table: an image label.
type Label struct {
	Name, Value string
}

// Resolved is the file a package coordinate names in its registry.
type Resolved struct {
	URL string
	// Name is the registry's name of the file, which the downloaded file keeps.
	Name string
	// Authorization is the Authorization header the registry's host file gives for URL,
	// such as ~/.npmrc's token; "" when http.servers holds the credentials, or none do.
	Authorization string
	// Verify starts the integrity check of one attempt: the bytes fetched from URL are
	// written to the hash, whose sum must be want. nil checks nothing.
	Verify func() (h hash.Hash, want []byte)
}

// Command is a program a run starts: Path with Args, in Dir. Env is NAME=value pairs
// added to the host's allowlisted variables.
type Command struct {
	Path string
	Args []string
	Dir  string
	Env  []string
}

// RunResult is what a finished run left: its exit code and each output stream.
type RunResult struct {
	ExitCode       int
	Stdout, Stderr []byte
}

// The file contracts are the built-in tools a scenario's steps use: they download files,
// check their checksums and the content of archives, and fetch the engine's
// artifacts. Every file they make is a scenario file, named by its alias; a URL or an
// artifact is fetched once and reused, unless an `again` sentence fetches it anew.
// A failed check wraps expect.ErrNotMet.

// Downloader downloads files over HTTP.
type Downloader interface {
	// FileIsDownloaded implements `When the file "{url}" is downloaded as "{string}"
	// [with the headers {table}]`: the URL with these headers is fetched on its first
	// use and reused after. headers is nil when the sentence has none.
	FileIsDownloaded(ctx context.Context, url, alias string, headers []Header) (context.Context, error)
	// FileIsDownloadedAgain implements `When the file "{url}" is downloaded again as
	// "{string}" [with the headers {table}]`: always fetched, into a new file.
	FileIsDownloadedAgain(ctx context.Context, url, alias string, headers []Header) (context.Context, error)
}

// Checksum checks and saves the checksums of scenario files.
type Checksum interface {
	// FileShouldHaveChecksum implements `Then file "{string}" should have the {enum}
	// checksum "{string}"`; the digest is hex, in any case.
	FileShouldHaveChecksum(ctx context.Context, file string, alg Algorithm, digest string) error
	// FileShouldMatchChecksumFile implements `Then file "{string}" should match the
	// checksum file "{string}"`: the checksum file gives the digest for the file's
	// original name, and its length the algorithm.
	FileShouldMatchChecksumFile(ctx context.Context, file string, sums FileRef) error
	// ChecksumIsSaved implements `When the {enum} checksum of file "{string}" is saved
	// as "{string}"`: the hex digest becomes the value key.
	ChecksumIsSaved(ctx context.Context, alg Algorithm, file, key string) (context.Context, error)
}

// Archive checks the content of archives: zip and the rest of its family (jar, war, ear,
// apk), and tar, plain or compressed (gzip, zstd, xz, bzip2, lz4 and more). An entry is
// a path inside the archive; directory entries are ignored, and an archive with an entry
// that leaves it, a symbolic link, a hard link, a device or a named pipe is refused.
type Archive interface {
	// ArchiveShouldContainEntry implements `Then archive "{string}" should contain "{string}"`.
	ArchiveShouldContainEntry(ctx context.Context, archive, entry string) error
	// ArchiveShouldNotContainEntry implements `Then archive "{string}" should not contain "{string}"`.
	ArchiveShouldNotContainEntry(ctx context.Context, archive, entry string) error
	// ArchiveShouldContain implements `Then archive "{string}" should contain {table}`:
	// each row matches at least one file entry.
	ArchiveShouldContain(ctx context.Context, archive string, entries []Entry) error
	// ArchiveShouldContainExactly implements `Then archive "{string}" should contain
	// exactly {table}`: besides, every file entry is matched by some row.
	ArchiveShouldContainExactly(ctx context.Context, archive string, entries []Entry) error
	// ArchiveShouldNotContain implements `Then archive "{string}" should not contain
	// {table}`: no row matches any file entry.
	ArchiveShouldNotContain(ctx context.Context, archive string, entries []Entry) error
	// ArchiveEntryShouldContain implements `Then archive "{string}" entry "{string}"
	// should contain "{string}"`.
	ArchiveEntryShouldContain(ctx context.Context, archive, entry, text string) error
	// ArchiveEntryShouldNotContain implements `Then archive "{string}" entry "{string}"
	// should not contain "{string}"`.
	ArchiveEntryShouldNotContain(ctx context.Context, archive, entry, text string) error
	// ArchiveEntryShouldMatch implements `Then archive "{string}" entry "{string}"
	// should match "{regexp}"`.
	ArchiveEntryShouldMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error
	// ArchiveEntryShouldNotMatch implements `Then archive "{string}" entry "{string}"
	// should not match "{regexp}"`.
	ArchiveEntryShouldNotMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error
	// ArchiveEntryIsSaved implements `When archive "{string}" entry "{string}" is saved
	// as "{string}"`: the entry's UTF-8 content becomes the value key.
	ArchiveEntryIsSaved(ctx context.Context, archive, entry, key string) (context.Context, error)
	// ArchiveEntryIsExtracted implements `When archive "{string}" entry "{string}" is
	// extracted as "{string}"`: the entry becomes a scenario file.
	ArchiveEntryIsExtracted(ctx context.Context, archive, entry, alias string) (context.Context, error)
	// DownloadedArchiveShouldContain implements `Then the file "{url}" downloaded as
	// "{string}" should contain {table}`, downloading it as FileIsDownloaded does.
	DownloadedArchiveShouldContain(ctx context.Context, url, alias string, entries []Entry) error
	// DownloadedArchiveShouldContainExactly implements `Then the file "{url}" downloaded
	// as "{string}" should contain exactly {table}`.
	DownloadedArchiveShouldContainExactly(ctx context.Context, url, alias string, entries []Entry) error
}

// Artifacts downloads the engine's artifacts and checks them: a workflow's (GitHub), a
// job's single file or its whole archive (GitLab). A table check of a job that names
// several matrix members checks each; a download or a checksum needs exactly one.
type Artifacts interface {
	// WorkflowArtifactIsDownloaded implements `When the workflow artifact "{string}" is
	// downloaded as "{string}"`.
	WorkflowArtifactIsDownloaded(ctx context.Context, name, alias string) (context.Context, error)
	// WorkflowArtifactIsDownloadedAgain implements `When the workflow artifact
	// "{string}" is downloaded again as "{string}"`.
	WorkflowArtifactIsDownloadedAgain(ctx context.Context, name, alias string) (context.Context, error)
	// WorkflowArtifactShouldContain implements `Then the workflow artifact "{string}"
	// should contain {table}`.
	WorkflowArtifactShouldContain(ctx context.Context, name string, entries []Entry) error
	// WorkflowArtifactShouldContainExactly implements `Then the workflow artifact
	// "{string}" should contain exactly {table}`.
	WorkflowArtifactShouldContainExactly(ctx context.Context, name string, entries []Entry) error
	// WorkflowArtifactShouldNotContain implements `Then the workflow artifact
	// "{string}" should not contain {table}`.
	WorkflowArtifactShouldNotContain(ctx context.Context, name string, entries []Entry) error
	// WorkflowArtifactShouldHaveChecksum implements `Then the workflow artifact
	// "{string}" should have the {enum} checksum "{string}"`.
	WorkflowArtifactShouldHaveChecksum(ctx context.Context, name string, alg Algorithm, digest string) error
	// WorkflowArtifactShouldMatchChecksumFile implements `Then the workflow artifact
	// "{string}" should match the checksum file "{string}"`.
	WorkflowArtifactShouldMatchChecksumFile(ctx context.Context, name string, sums FileRef) error

	// JobArtifactIsDownloaded implements `When job "{string}" artifact "{string}" is
	// downloaded as "{string}"`: one file of the job's artifacts.
	JobArtifactIsDownloaded(ctx context.Context, job, path, alias string) (context.Context, error)
	// JobArtifactIsDownloadedAgain implements `When job "{string}" artifact "{string}"
	// is downloaded again as "{string}"`.
	JobArtifactIsDownloadedAgain(ctx context.Context, job, path, alias string) (context.Context, error)
	// JobArtifactsAreDownloaded implements `When job "{string}" artifacts are
	// downloaded as "{string}"`: the job's whole artifacts archive.
	JobArtifactsAreDownloaded(ctx context.Context, job, alias string) (context.Context, error)
	// JobArtifactsAreDownloadedAgain implements `When job "{string}" artifacts are
	// downloaded again as "{string}"`.
	JobArtifactsAreDownloadedAgain(ctx context.Context, job, alias string) (context.Context, error)
	// JobArtifactShouldContain implements `Then job "{string}" artifact "{string}"
	// should contain {table}`.
	JobArtifactShouldContain(ctx context.Context, job, path string, entries []Entry) error
	// JobArtifactShouldContainExactly implements `Then job "{string}" artifact
	// "{string}" should contain exactly {table}`.
	JobArtifactShouldContainExactly(ctx context.Context, job, path string, entries []Entry) error
	// JobArtifactShouldNotContain implements `Then job "{string}" artifact "{string}"
	// should not contain {table}`.
	JobArtifactShouldNotContain(ctx context.Context, job, path string, entries []Entry) error
	// JobArtifactsShouldContain implements `Then job "{string}" artifacts should
	// contain {table}`.
	JobArtifactsShouldContain(ctx context.Context, job string, entries []Entry) error
	// JobArtifactsShouldContainExactly implements `Then job "{string}" artifacts should
	// contain exactly {table}`.
	JobArtifactsShouldContainExactly(ctx context.Context, job string, entries []Entry) error
	// JobArtifactsShouldNotContain implements `Then job "{string}" artifacts should not
	// contain {table}`.
	JobArtifactsShouldNotContain(ctx context.Context, job string, entries []Entry) error
	// JobArtifactShouldHaveChecksum implements `Then job "{string}" artifact "{string}"
	// should have the {enum} checksum "{string}"`.
	JobArtifactShouldHaveChecksum(ctx context.Context, job, path string, alg Algorithm, digest string) error
	// JobArtifactShouldMatchChecksumFile implements `Then job "{string}" artifact
	// "{string}" should match the checksum file "{string}"`.
	JobArtifactShouldMatchChecksumFile(ctx context.Context, job, path string, sums FileRef) error
	// JobArtifactShouldMatchChecksumArtifact implements `Then job "{string}" artifact
	// "{string}" should match the checksum artifact "{string}"`: sums is another file of
	// the same job's artifacts.
	JobArtifactShouldMatchChecksumArtifact(ctx context.Context, job, path, sums string) error
}

// Packages checks and fetches the packages of a Maven or an npm registry, each named by
// an exact coordinate: groupId:artifactId[:extension[:classifier]]:version for Maven,
// name@version for npm. A coordinate that does not parse fails, naming the expected form.
type Packages interface {
	// PackageShouldExist implements `Then the {enum:maven,npm} package "{string}" should
	// exist`: it waits while the registry answers not found, up to registries.<eco>.pull_wait.
	PackageShouldExist(ctx context.Context, eco Ecosystem, coordinate string) error
	// PackageShouldNotExist implements `Then no {enum:maven,npm} package "{string}"
	// should exist`, checked once.
	PackageShouldNotExist(ctx context.Context, eco Ecosystem, coordinate string) error
	// PackageIsDownloaded implements `When the {enum:maven,npm} package "{string}" is
	// downloaded as "{string}"`: it waits as PackageShouldExist does, then fetches the
	// file, verified against the registry's checksum, as a scenario file.
	PackageIsDownloaded(ctx context.Context, eco Ecosystem, coordinate, alias string) (context.Context, error)
}

// Files checks the text of scenario files.
type Files interface {
	// FileShouldContain implements `Then file "{string}" should contain "{string}"`.
	FileShouldContain(ctx context.Context, file, text string) error
	// FileShouldNotContain implements `Then file "{string}" should not contain "{string}"`.
	FileShouldNotContain(ctx context.Context, file, text string) error
	// FileShouldMatch implements `Then file "{string}" should match "{regexp}"`.
	FileShouldMatch(ctx context.Context, file string, re *regexp.Regexp) error
	// FileShouldNotMatch implements `Then file "{string}" should not match "{regexp}"`.
	FileShouldNotMatch(ctx context.Context, file string, re *regexp.Regexp) error
}

// Images checks OCI images in their registry, reading only their manifest and config,
// with no daemon. An image is a reference with a tag or a digest; one with neither is
// refused.
type Images interface {
	// ImageShouldExist implements `Then the image "{string}" should exist`: it waits
	// while the registry answers not found, up to registries.container.pull_wait.
	ImageShouldExist(ctx context.Context, image string) error
	// ImageShouldNotExist implements `Then no image "{string}" should exist`, checked once.
	ImageShouldNotExist(ctx context.Context, image string) error
	// ImageShouldHaveLabels implements `Then the image "{string}" should have the labels
	// {table}`, read from the config of registries.container.platform.
	ImageShouldHaveLabels(ctx context.Context, image string, labels []Label) error
	// ImageShouldBeImage implements `Then the image "{string}" should be the image
	// "{string}"`: both references have the same digest.
	ImageShouldBeImage(ctx context.Context, image, other string) error
	// ImageDigestIsSaved implements `When the image "{string}" digest is saved as
	// "{string}"`: the digest as published, an index's for a multi-arch tag.
	ImageDigestIsSaved(ctx context.Context, image, key string) (context.Context, error)
}

// Runs runs scenario files and checks the last result: every run, a container's
// included, replaces it. A run fails only when its program cannot start, an output
// stream exceeds execution.commands.max_output or the scenario ends; its exit code is
// for the assertions, which fail when nothing has run yet.
type Runs interface {
	// FileIsRun implements `When file "{string}" is run [with the arguments
	// ["{[]string}"]]`. args is nil when the sentence has none.
	FileIsRun(ctx context.Context, file string, args []string) (context.Context, error)
	// JarIsRun implements `When jar "{string}" is run [with the arguments
	// ["{[]string}"]]` with java -jar.
	JarIsRun(ctx context.Context, jar string, args []string) (context.Context, error)
	// ExitCodeShouldBe implements `Then the exit code should be {int}`.
	ExitCodeShouldBe(ctx context.Context, code int) error
	// OutputShouldContain implements `Then the output should contain "{string}"`.
	OutputShouldContain(ctx context.Context, text string) error
	// OutputShouldNotContain implements `Then the output should not contain "{string}"`.
	OutputShouldNotContain(ctx context.Context, text string) error
	// OutputShouldMatch implements `Then the output should match "{regexp}"`.
	OutputShouldMatch(ctx context.Context, re *regexp.Regexp) error
	// OutputShouldNotMatch implements `Then the output should not match "{regexp}"`.
	OutputShouldNotMatch(ctx context.Context, re *regexp.Regexp) error
	// ErrorOutputShouldContain implements `Then the error output should contain "{string}"`.
	ErrorOutputShouldContain(ctx context.Context, text string) error
	// ErrorOutputShouldNotContain implements `Then the error output should not contain
	// "{string}"`.
	ErrorOutputShouldNotContain(ctx context.Context, text string) error
	// ErrorOutputShouldMatch implements `Then the error output should match "{regexp}"`.
	ErrorOutputShouldMatch(ctx context.Context, re *regexp.Regexp) error
	// ErrorOutputShouldNotMatch implements `Then the error output should not match
	// "{regexp}"`.
	ErrorOutputShouldNotMatch(ctx context.Context, re *regexp.Regexp) error
}

// Containers runs containers with registries.container.provider, pulling the image each
// time and passing none of the host's environment. A container is named by its alias
// within the scenario; every one started is removed when the scenario ends.
type Containers interface {
	// ContainerIsRun implements `When container "{string}" is run from the image
	// "{string}" [with the arguments ["{[]string}"]]`, to completion. args is nil when
	// the sentence has none.
	ContainerIsRun(ctx context.Context, alias, image string, args []string) (context.Context, error)
	// ContainerIsStarted implements `When container "{string}" is started from the image
	// "{string}"`, in the background.
	ContainerIsStarted(ctx context.Context, alias, image string) (context.Context, error)
	// ContainerRuns implements `When container "{string}" runs ["{[]string}"]` in a
	// container the scenario started.
	ContainerRuns(ctx context.Context, alias string, args []string) (context.Context, error)
}
