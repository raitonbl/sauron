package service

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"fmt"
	"hash"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var (
	errUnknownAlgorithm = errors.New("service: unknown checksum algorithm")
	ErrFileRef          = errors.New("service: file reference")
	// ErrNotFound is wrapped by a registry tool when the registry answers that it does not
	// have the package or the image, so a sentence that waits for one tries again.
	ErrNotFound = errors.New("service: not found")
)

type Algorithm string

const (
	AlgorithmMD5    Algorithm = "md5"
	AlgorithmSHA1   Algorithm = "sha1"
	AlgorithmSHA256 Algorithm = "sha256"
	AlgorithmSHA512 Algorithm = "sha512"
)

// Algorithms are the weakest first.
var Algorithms = []Algorithm{AlgorithmMD5, AlgorithmSHA1, AlgorithmSHA256, AlgorithmSHA512}

func (a Algorithm) New() hash.Hash {
	switch a {
	case AlgorithmMD5:
		return md5.New()
	case AlgorithmSHA1:
		return sha1.New()
	case AlgorithmSHA256:
		return sha256.New()
	case AlgorithmSHA512:
		return sha512.New()
	default:
		return nil
	}
}

func (a *Algorithm) UnmarshalText(text []byte) error {
	if !slices.Contains(Algorithms, Algorithm(text)) {
		return fmt.Errorf("%w: %q", errUnknownAlgorithm, text)
	}
	*a = Algorithm(text)
	return nil
}

// Exactly one field of a FileRef is set.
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

// Header is never a credential.
type Header struct {
	Name, Value string
}

type Label struct {
	Name, Value string
}

type Resolved struct {
	URL  string
	Name string
	// Authorization is the Authorization header the registry's host file gives for URL,
	// such as ~/.npmrc's token; "" when http.servers holds the credentials, or none do.
	Authorization string
	// Verify starts the integrity check of one attempt: the bytes fetched from URL are
	// written to the hash, whose sum must be want. nil checks nothing.
	Verify func() (h hash.Hash, want []byte)
}

// Env of a Command is NAME=value pairs added to the host's allowlisted variables.
type Command struct {
	Path string
	Args []string
	Dir  string
	Env  []string
}

type RunResult struct {
	ExitCode       int
	Stdout, Stderr []byte
}

// Every file the file contracts make is a scenario file, named by its alias; a URL or an
// artifact is fetched once and reused, unless an `again` sentence fetches it anew.
// A failed check wraps expect.ErrNotMet.

type Downloader interface {
	FileIsDownloaded(ctx context.Context, url, alias string, headers []Header) (context.Context, error)
	FileIsDownloadedAgain(ctx context.Context, url, alias string, headers []Header) (context.Context, error)
}

type Checksum interface {
	// The digest is hex, in any case.
	FileShouldHaveChecksum(ctx context.Context, file string, alg Algorithm, digest string) error
	// The checksum file gives the digest for the file's original name, and its length the
	// algorithm.
	FileShouldMatchChecksumFile(ctx context.Context, file string, sums FileRef) error
	// The hex digest becomes the value key.
	ChecksumIsSaved(ctx context.Context, alg Algorithm, file, key string) (context.Context, error)
}

// Archive checks the content of archives: zip and the rest of its family (jar, war, ear,
// apk), and tar, plain or compressed (gzip, zstd, xz, bzip2, lz4 and more). An entry is
// a path inside the archive; directory entries are ignored, and an archive with an entry
// that leaves it, a symbolic link, a hard link, a device or a named pipe is refused.
type Archive interface {
	ArchiveShouldContainEntry(ctx context.Context, archive, entry string) error
	ArchiveShouldNotContainEntry(ctx context.Context, archive, entry string) error
	// Each row matches at least one file entry.
	ArchiveShouldContain(ctx context.Context, archive string, entries []Entry) error
	// Besides, every file entry is matched by some row.
	ArchiveShouldContainExactly(ctx context.Context, archive string, entries []Entry) error
	// No row matches any file entry.
	ArchiveShouldNotContain(ctx context.Context, archive string, entries []Entry) error
	ArchiveEntryShouldContain(ctx context.Context, archive, entry, text string) error
	ArchiveEntryShouldNotContain(ctx context.Context, archive, entry, text string) error
	ArchiveEntryShouldMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error
	ArchiveEntryShouldNotMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error
	// The entry's UTF-8 content becomes the value key.
	ArchiveEntryIsSaved(ctx context.Context, archive, entry, key string) (context.Context, error)
	// The entry becomes a scenario file.
	ArchiveEntryIsExtracted(ctx context.Context, archive, entry, alias string) (context.Context, error)
	// Downloading it as FileIsDownloaded does.
	DownloadedArchiveShouldContain(ctx context.Context, url, alias string, entries []Entry) error
	DownloadedArchiveShouldContainExactly(ctx context.Context, url, alias string, entries []Entry) error
}

// Artifacts downloads the engine's artifacts and checks them: a workflow's (GitHub), a
// job's single file or its whole archive (GitLab). A table check of a job that names
// several matrix members checks each; a download or a checksum needs exactly one.
type Artifacts interface {
	WorkflowArtifactIsDownloaded(ctx context.Context, name, alias string) (context.Context, error)
	WorkflowArtifactIsDownloadedAgain(ctx context.Context, name, alias string) (context.Context, error)
	WorkflowArtifactShouldContain(ctx context.Context, name string, entries []Entry) error
	WorkflowArtifactShouldContainExactly(ctx context.Context, name string, entries []Entry) error
	WorkflowArtifactShouldNotContain(ctx context.Context, name string, entries []Entry) error
	WorkflowArtifactShouldHaveChecksum(ctx context.Context, name string, alg Algorithm, digest string) error
	WorkflowArtifactShouldMatchChecksumFile(ctx context.Context, name string, sums FileRef) error

	JobArtifactIsDownloaded(ctx context.Context, job, path, alias string) (context.Context, error)
	JobArtifactIsDownloadedAgain(ctx context.Context, job, path, alias string) (context.Context, error)
	JobArtifactsAreDownloaded(ctx context.Context, job, alias string) (context.Context, error)
	JobArtifactsAreDownloadedAgain(ctx context.Context, job, alias string) (context.Context, error)
	JobArtifactShouldContain(ctx context.Context, job, path string, entries []Entry) error
	JobArtifactShouldContainExactly(ctx context.Context, job, path string, entries []Entry) error
	JobArtifactShouldNotContain(ctx context.Context, job, path string, entries []Entry) error
	JobArtifactsShouldContain(ctx context.Context, job string, entries []Entry) error
	JobArtifactsShouldContainExactly(ctx context.Context, job string, entries []Entry) error
	JobArtifactsShouldNotContain(ctx context.Context, job string, entries []Entry) error
	JobArtifactShouldHaveChecksum(ctx context.Context, job, path string, alg Algorithm, digest string) error
	JobArtifactShouldMatchChecksumFile(ctx context.Context, job, path string, sums FileRef) error
	// Sums is another file of the same job's artifacts.
	JobArtifactShouldMatchChecksumArtifact(ctx context.Context, job, path, sums string) error
}

// Packages checks and fetches the packages of a Maven or an npm registry, each named by
// an exact coordinate: groupId:artifactId[:extension[:classifier]]:version for Maven,
// name@version for npm. A coordinate that does not parse fails, naming the expected form.
type Packages interface {
	// It waits while the registry answers not found, up to registries.<eco>.pull_wait.
	PackageShouldExist(ctx context.Context, eco PackageEcosystem, coordinate string) error
	// Checked once.
	PackageShouldNotExist(ctx context.Context, eco PackageEcosystem, coordinate string) error
	// It waits as PackageShouldExist does, then fetches the file, verified against the
	// registry's checksum, as a scenario file.
	PackageIsDownloaded(ctx context.Context, eco PackageEcosystem, coordinate, alias string) (context.Context, error)
}

type Files interface {
	FileShouldContain(ctx context.Context, file, text string) error
	FileShouldNotContain(ctx context.Context, file, text string) error
	FileShouldMatch(ctx context.Context, file string, re *regexp.Regexp) error
	FileShouldNotMatch(ctx context.Context, file string, re *regexp.Regexp) error
}

// Images checks OCI images in their registry, reading only their manifest and config,
// with no daemon. An image is a reference with a tag or a digest; one with neither is
// refused.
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

// Commands runs scenario files and checks the last result: every run, a container's
// included, replaces it. A run fails only when its program cannot start, an output
// stream exceeds execution.commands.max_output or the scenario ends; its exit code is
// for the assertions, which fail when nothing has run yet.
type Commands interface {
	FileIsRun(ctx context.Context, file string, args []string) (context.Context, error)
	// With java -jar.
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

// Containers runs containers with registries.container.provider, pulling the image each
// time and passing none of the host's environment. A container is named by its alias
// within the scenario; every one started is removed when the scenario ends.
type Containers interface {
	// To completion.
	ContainerIsRun(ctx context.Context, alias, image string, args []string) (context.Context, error)
	// In the background.
	ContainerIsStarted(ctx context.Context, alias, image string) (context.Context, error)
	// In a container the scenario started.
	ContainerRuns(ctx context.Context, alias string, args []string) (context.Context, error)
}
