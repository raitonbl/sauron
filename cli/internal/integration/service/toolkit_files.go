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
	ErrInvalidFileRef   = errors.New("service: file reference")
)

type Algorithm string

const (
	AlgorithmMD5    Algorithm = "md5"
	AlgorithmSHA1   Algorithm = "sha1"
	AlgorithmSHA256 Algorithm = "sha256"
	AlgorithmSHA512 Algorithm = "sha512"
)

// All algorithms, the weakest first.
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

// A URL that holds credentials is refused without being quoted.
func (r *FileRef) UnmarshalText(text []byte) error {
	s := string(text)
	if s == "" {
		return fmt.Errorf("%w: neither an alias nor a URL", ErrInvalidFileRef)
	}
	if !strings.Contains(s, "://") {
		*r = FileRef{Alias: s}
		return nil
	}
	u, err := url.Parse(s)
	switch {
	case err == nil && u.User != nil:
		return fmt.Errorf("%w: the URL holds credentials: set them in http.servers", ErrInvalidFileRef)
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "":
		return fmt.Errorf("%w %q: not an http or https URL", ErrInvalidFileRef, s)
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

// Never carries a credential.
type Header struct {
	Name, Value string
}

// A URL or an artifact is fetched once and reused, unless an `again` sentence fetches it
// anew. A failed check wraps expect.ErrNotMet.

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
