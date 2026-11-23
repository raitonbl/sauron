package builtin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	nethttp "net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/spf13/afero"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive/codecs"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive/tar"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive/zip"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/checksum"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/http"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

var (
	errSeveralJobs = errors.New("builtin: a download or a checksum needs one job, not a matrix")
	errDigest      = errors.New("builtin: artifact digest")
)

// Toolkit is a scenario's built-in tools. The tools (http, checksum, archive) and the
// providers never see each other: they meet only here, the providers through
// service.ArtifactSource.
type Toolkit interface {
	service.Downloader
	service.Checksum
	service.Archive
	service.Artifacts
}

// ToolkitFactory builds a scenario's Toolkit on its workspace, its State and its Driver.
type ToolkitFactory func(ws *workspace.Workspace, files service.FileState, values service.ValueState, source service.ArtifactSource) Toolkit

// downloader is builtin/http: one attempt of a GET, retryable errors marked.
type downloader interface {
	Download(ctx context.Context, url string, headers []service.Header, w io.Writer) error
}

// hasher is builtin/checksum.
type hasher interface {
	Sum(path string, alg service.Algorithm) (string, error)
	Verify(path string, alg service.Algorithm, digest string) error
	VerifyFile(path, sums string) error
}

// archiver is builtin/archive.
type archiver interface {
	ShouldContain(ctx context.Context, path string, entries []service.Entry) error
	ShouldContainExactly(ctx context.Context, path string, entries []service.Entry) error
	ShouldNotContain(ctx context.Context, path string, entries []service.Entry) error
	ShouldContainEntry(ctx context.Context, path, entry string) error
	ShouldNotContainEntry(ctx context.Context, path, entry string) error
	Read(ctx context.Context, path, entry string) ([]byte, error)
	Extract(ctx context.Context, path, entry string, w io.Writer) error
}

// newToolkitFactory builds the tools once; each scenario's Toolkit shares them.
func newToolkitFactory(cfg config.Configuration, hc *nethttp.Client, fs afero.Fs) (ToolkitFactory, error) {
	d, err := http.New(cfg, hc, fs)
	if err != nil {
		return nil, err
	}
	h, a := checksum.New(), newArchiver(cfg.Archive)
	maxSize := int64(cfg.HTTP.Download.MaxSize)
	return func(ws *workspace.Workspace, files service.FileState, values service.ValueState, source service.ArtifactSource) Toolkit {
		return &toolkit{downloader: d, hasher: h, archiver: a, maxSize: maxSize, ws: ws, files: files, values: values, source: source}
	}, nil
}

// newArchiver detects zip, tar, then each compression of a tar or of one file.
func newArchiver(limits config.Archive) *archive.Archiver {
	formats := []archive.Format{zip.Format{}, tar.Format{}, codecs.New(codecs.Gzip{}, tar.Format{})}
	for _, c := range codecs.Library() {
		formats = append(formats, codecs.New(c, tar.Format{}))
	}
	return archive.New(limits, formats...)
}

type toolkit struct {
	downloader downloader
	hasher     hasher
	archiver   archiver
	maxSize    int64
	ws         *workspace.Workspace
	files      service.FileState
	values     service.ValueState
	source     service.ArtifactSource
}

func (t *toolkit) FileIsDownloaded(ctx context.Context, rawURL, alias string, headers []service.Header) (context.Context, error) {
	_, err := t.download(ctx, rawURL, alias, headers, false)
	return ctx, err
}

func (t *toolkit) FileIsDownloadedAgain(ctx context.Context, rawURL, alias string, headers []service.Header) (context.Context, error) {
	_, err := t.download(ctx, rawURL, alias, headers, true)
	return ctx, err
}

func (t *toolkit) download(ctx context.Context, rawURL, alias string, headers []service.Header, again bool) (string, error) {
	var name string
	if u, err := url.Parse(rawURL); err == nil {
		name = u.Path
	}
	return t.ws.Fetch(ctx, downloadKey(rawURL, headers), name, alias, again, func(ctx context.Context, w io.Writer) error { //nolint:wrapcheck // the workspace names the file
		return t.downloader.Download(ctx, rawURL, headers, w)
	})
}

// downloadKey is the URL and the headers, sorted, so their order in the table does not
// make another download.
func downloadKey(rawURL string, headers []service.Header) string {
	lines := make([]string, 0, len(headers))
	for _, h := range headers {
		lines = append(lines, textproto.CanonicalMIMEHeaderKey(h.Name)+": "+h.Value)
	}
	slices.Sort(lines)
	return strings.Join(append([]string{rawURL}, lines...), "\n")
}

// ref is the path of r's file, downloaded when r is a URL.
func (t *toolkit) ref(ctx context.Context, r service.FileRef) (string, error) {
	if r.URL != "" {
		return t.download(ctx, r.URL, "", nil, false)
	}
	return t.files.GetFile(r.Alias) //nolint:wrapcheck // the State names the file
}

func (t *toolkit) onFile(alias string, check func(path string) error) error {
	p, err := t.files.GetFile(alias)
	if err != nil {
		return err //nolint:wrapcheck // the State names the file
	}
	return check(p)
}

func (t *toolkit) FileShouldHaveChecksum(_ context.Context, file string, alg service.Algorithm, digest string) error {
	return t.onFile(file, func(p string) error { return t.hasher.Verify(p, alg, digest) })
}

func (t *toolkit) FileShouldMatchChecksumFile(ctx context.Context, file string, sums service.FileRef) error {
	return t.onFile(file, func(p string) error {
		s, err := t.ref(ctx, sums)
		if err != nil {
			return err
		}
		return t.hasher.VerifyFile(p, s)
	})
}

func (t *toolkit) ChecksumIsSaved(ctx context.Context, alg service.Algorithm, file, key string) (context.Context, error) {
	return ctx, t.onFile(file, func(p string) error {
		sum, err := t.hasher.Sum(p, alg)
		if err != nil {
			return err
		}
		return t.values.Set(key, sum)
	})
}

func (t *toolkit) ArchiveShouldContainEntry(ctx context.Context, archive, entry string) error {
	return t.onFile(archive, func(p string) error { return t.archiver.ShouldContainEntry(ctx, p, entry) })
}

func (t *toolkit) ArchiveShouldNotContainEntry(ctx context.Context, archive, entry string) error {
	return t.onFile(archive, func(p string) error { return t.archiver.ShouldNotContainEntry(ctx, p, entry) })
}

func (t *toolkit) ArchiveShouldContain(ctx context.Context, archive string, entries []service.Entry) error {
	return t.onFile(archive, func(p string) error { return t.archiver.ShouldContain(ctx, p, entries) })
}

func (t *toolkit) ArchiveShouldContainExactly(ctx context.Context, archive string, entries []service.Entry) error {
	return t.onFile(archive, func(p string) error { return t.archiver.ShouldContainExactly(ctx, p, entries) })
}

func (t *toolkit) ArchiveShouldNotContain(ctx context.Context, archive string, entries []service.Entry) error {
	return t.onFile(archive, func(p string) error { return t.archiver.ShouldNotContain(ctx, p, entries) })
}

// onEntry checks the content of entry; a failed check says what the entry fails to do.
func (t *toolkit) onEntry(ctx context.Context, archive, entry string, fails func(content []byte) string) error {
	return t.onFile(archive, func(p string) error {
		content, err := t.archiver.Read(ctx, p, entry)
		if err != nil {
			return err
		}
		if failure := fails(content); failure != "" {
			return fmt.Errorf("%w: archive %s entry %s %s", expect.ErrNotMet, archive, entry, failure)
		}
		return nil
	})
}

func (t *toolkit) ArchiveEntryShouldContain(ctx context.Context, archive, entry, text string) error {
	return t.onEntry(ctx, archive, entry, func(content []byte) string {
		if bytes.Contains(content, []byte(text)) {
			return ""
		}
		return fmt.Sprintf("does not contain %q", text)
	})
}

func (t *toolkit) ArchiveEntryShouldNotContain(ctx context.Context, archive, entry, text string) error {
	return t.onEntry(ctx, archive, entry, func(content []byte) string {
		if !bytes.Contains(content, []byte(text)) {
			return ""
		}
		return fmt.Sprintf("contains %q", text)
	})
}

func (t *toolkit) ArchiveEntryShouldMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error {
	return t.onEntry(ctx, archive, entry, func(content []byte) string {
		if re.Match(content) {
			return ""
		}
		return "does not match `" + re.String() + "`"
	})
}

func (t *toolkit) ArchiveEntryShouldNotMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error {
	return t.onEntry(ctx, archive, entry, func(content []byte) string {
		if !re.Match(content) {
			return ""
		}
		return "matches `" + re.String() + "`"
	})
}

func (t *toolkit) ArchiveEntryIsSaved(ctx context.Context, archive, entry, key string) (context.Context, error) {
	return ctx, t.onFile(archive, func(p string) error {
		content, err := t.archiver.Read(ctx, p, entry)
		if err != nil {
			return err
		}
		if !utf8.Valid(content) {
			return fmt.Errorf("builtin: archive %s entry %s: not UTF-8 text", archive, entry)
		}
		return t.values.Set(key, string(content))
	})
}

// ArchiveEntryIsExtracted goes through the workspace, so the entry of one archive file is
// extracted once; archive.max_extracted_size bounds it, not the download limit.
func (t *toolkit) ArchiveEntryIsExtracted(ctx context.Context, archive, entry, alias string) (context.Context, error) {
	return ctx, t.onFile(archive, func(p string) error {
		_, err := t.ws.Extract(ctx, "archive:"+p+"!"+entry, entry, alias, func(ctx context.Context, w io.Writer) error {
			return t.archiver.Extract(ctx, p, entry, w)
		})
		return err //nolint:wrapcheck // the workspace names the file
	})
}

func (t *toolkit) DownloadedArchiveShouldContain(ctx context.Context, rawURL, alias string, entries []service.Entry) error {
	p, err := t.download(ctx, rawURL, alias, nil, false)
	if err != nil {
		return err
	}
	return t.archiver.ShouldContain(ctx, p, entries)
}

func (t *toolkit) DownloadedArchiveShouldContainExactly(ctx context.Context, rawURL, alias string, entries []service.Entry) error {
	p, err := t.download(ctx, rawURL, alias, nil, false)
	if err != nil {
		return err
	}
	return t.archiver.ShouldContainExactly(ctx, p, entries)
}

// fetch refuses an artifact the service says is too large before fetching it, and checks
// the digest the service publishes on each attempt.
func (t *toolkit) fetch(ctx context.Context, a service.Artifact, alias string, again bool) (string, error) {
	if t.maxSize > 0 && a.Size > t.maxSize {
		return "", fmt.Errorf("%w: artifact %s is %d bytes, more than %d", workspace.ErrTooLarge, a.Name, a.Size, t.maxSize)
	}
	return t.ws.Fetch(ctx, a.Key, a.Name, alias, again, verified(a)) //nolint:wrapcheck // the workspace names the file
}

func verified(a service.Artifact) workspace.FetchFunc {
	if a.Digest == "" {
		return a.Fetch
	}
	return func(ctx context.Context, w io.Writer) error {
		alg, want, ok := strings.Cut(a.Digest, ":")
		if !ok || alg != string(service.AlgorithmSHA256) {
			return fmt.Errorf("%w: %s: %q is not sha256:<hex>", errDigest, a.Name, a.Digest)
		}
		h := sha256.New()
		if err := a.Fetch(ctx, io.MultiWriter(w, h)); err != nil {
			return err
		}
		if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, want) {
			return fmt.Errorf("%w: %s: sha256 is %s, the service says %s", errDigest, a.Name, got, want)
		}
		return nil
	}
}

// single is the one artifact of a job that may name several matrix members.
func single(job string, artifacts []service.Artifact) (service.Artifact, error) {
	if len(artifacts) != 1 {
		return service.Artifact{}, fmt.Errorf("%w: job %q names %d", errSeveralJobs, job, len(artifacts))
	}
	return artifacts[0], nil
}

// each fetches every artifact and checks it, naming the artifact that fails when there
// are several.
func (t *toolkit) each(ctx context.Context, artifacts []service.Artifact, check func(path string) error) error {
	errs := make([]error, 0, len(artifacts))
	for _, a := range artifacts {
		p, err := t.fetch(ctx, a, "", false)
		if err == nil {
			err = check(p)
		}
		if err != nil && len(artifacts) > 1 {
			err = fmt.Errorf("%s: %w", a.Key, err)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (t *toolkit) workflowArtifact(ctx context.Context, name, alias string, again bool) (string, error) {
	a, err := t.source.WorkflowArtifact(ctx, name)
	if err != nil {
		return "", err //nolint:wrapcheck // the provider names the artifact
	}
	return t.fetch(ctx, a, alias, again)
}

func (t *toolkit) onWorkflowArtifact(ctx context.Context, name string, check func(path string) error) error {
	p, err := t.workflowArtifact(ctx, name, "", false)
	if err != nil {
		return err
	}
	return check(p)
}

func (t *toolkit) WorkflowArtifactIsDownloaded(ctx context.Context, name, alias string) (context.Context, error) {
	_, err := t.workflowArtifact(ctx, name, alias, false)
	return ctx, err
}

func (t *toolkit) WorkflowArtifactIsDownloadedAgain(ctx context.Context, name, alias string) (context.Context, error) {
	_, err := t.workflowArtifact(ctx, name, alias, true)
	return ctx, err
}

func (t *toolkit) WorkflowArtifactShouldContain(ctx context.Context, name string, entries []service.Entry) error {
	return t.onWorkflowArtifact(ctx, name, func(p string) error { return t.archiver.ShouldContain(ctx, p, entries) })
}

func (t *toolkit) WorkflowArtifactShouldContainExactly(ctx context.Context, name string, entries []service.Entry) error {
	return t.onWorkflowArtifact(ctx, name, func(p string) error { return t.archiver.ShouldContainExactly(ctx, p, entries) })
}

func (t *toolkit) WorkflowArtifactShouldNotContain(ctx context.Context, name string, entries []service.Entry) error {
	return t.onWorkflowArtifact(ctx, name, func(p string) error { return t.archiver.ShouldNotContain(ctx, p, entries) })
}

func (t *toolkit) WorkflowArtifactShouldHaveChecksum(ctx context.Context, name string, alg service.Algorithm, digest string) error {
	return t.onWorkflowArtifact(ctx, name, func(p string) error { return t.hasher.Verify(p, alg, digest) })
}

func (t *toolkit) WorkflowArtifactShouldMatchChecksumFile(ctx context.Context, name string, sums service.FileRef) error {
	s, err := t.ref(ctx, sums)
	if err != nil {
		return err
	}
	return t.onWorkflowArtifact(ctx, name, func(p string) error { return t.hasher.VerifyFile(p, s) })
}

func (t *toolkit) jobArtifact(ctx context.Context, job, path, alias string, again bool) (string, error) {
	artifacts, err := t.source.JobArtifact(ctx, job, path)
	if err != nil {
		return "", err //nolint:wrapcheck // the provider names the artifact
	}
	a, err := single(job, artifacts)
	if err != nil {
		return "", err
	}
	return t.fetch(ctx, a, alias, again)
}

func (t *toolkit) jobArtifacts(ctx context.Context, job, alias string, again bool) (string, error) {
	artifacts, err := t.source.JobArtifacts(ctx, job)
	if err != nil {
		return "", err //nolint:wrapcheck // the provider names the artifact
	}
	a, err := single(job, artifacts)
	if err != nil {
		return "", err
	}
	return t.fetch(ctx, a, alias, again)
}

func (t *toolkit) onJobArtifact(ctx context.Context, job, path string, check func(path string) error) error {
	artifacts, err := t.source.JobArtifact(ctx, job, path)
	if err != nil {
		return err //nolint:wrapcheck // the provider names the artifact
	}
	return t.each(ctx, artifacts, check)
}

func (t *toolkit) onJobArtifacts(ctx context.Context, job string, check func(path string) error) error {
	artifacts, err := t.source.JobArtifacts(ctx, job)
	if err != nil {
		return err //nolint:wrapcheck // the provider names the artifact
	}
	return t.each(ctx, artifacts, check)
}

func (t *toolkit) JobArtifactIsDownloaded(ctx context.Context, job, path, alias string) (context.Context, error) {
	_, err := t.jobArtifact(ctx, job, path, alias, false)
	return ctx, err
}

func (t *toolkit) JobArtifactIsDownloadedAgain(ctx context.Context, job, path, alias string) (context.Context, error) {
	_, err := t.jobArtifact(ctx, job, path, alias, true)
	return ctx, err
}

func (t *toolkit) JobArtifactsAreDownloaded(ctx context.Context, job, alias string) (context.Context, error) {
	_, err := t.jobArtifacts(ctx, job, alias, false)
	return ctx, err
}

func (t *toolkit) JobArtifactsAreDownloadedAgain(ctx context.Context, job, alias string) (context.Context, error) {
	_, err := t.jobArtifacts(ctx, job, alias, true)
	return ctx, err
}

func (t *toolkit) JobArtifactShouldContain(ctx context.Context, job, path string, entries []service.Entry) error {
	return t.onJobArtifact(ctx, job, path, func(p string) error { return t.archiver.ShouldContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactShouldContainExactly(ctx context.Context, job, path string, entries []service.Entry) error {
	return t.onJobArtifact(ctx, job, path, func(p string) error { return t.archiver.ShouldContainExactly(ctx, p, entries) })
}

func (t *toolkit) JobArtifactShouldNotContain(ctx context.Context, job, path string, entries []service.Entry) error {
	return t.onJobArtifact(ctx, job, path, func(p string) error { return t.archiver.ShouldNotContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactsShouldContain(ctx context.Context, job string, entries []service.Entry) error {
	return t.onJobArtifacts(ctx, job, func(p string) error { return t.archiver.ShouldContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactsShouldContainExactly(ctx context.Context, job string, entries []service.Entry) error {
	return t.onJobArtifacts(ctx, job, func(p string) error { return t.archiver.ShouldContainExactly(ctx, p, entries) })
}

func (t *toolkit) JobArtifactsShouldNotContain(ctx context.Context, job string, entries []service.Entry) error {
	return t.onJobArtifacts(ctx, job, func(p string) error { return t.archiver.ShouldNotContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactShouldHaveChecksum(ctx context.Context, job, path string, alg service.Algorithm, digest string) error {
	p, err := t.jobArtifact(ctx, job, path, "", false)
	if err != nil {
		return err
	}
	return t.hasher.Verify(p, alg, digest)
}

func (t *toolkit) JobArtifactShouldMatchChecksumFile(ctx context.Context, job, path string, sums service.FileRef) error {
	p, err := t.jobArtifact(ctx, job, path, "", false)
	if err != nil {
		return err
	}
	s, err := t.ref(ctx, sums)
	if err != nil {
		return err
	}
	return t.hasher.VerifyFile(p, s)
}

func (t *toolkit) JobArtifactShouldMatchChecksumArtifact(ctx context.Context, job, path, sums string) error {
	p, err := t.jobArtifact(ctx, job, path, "", false)
	if err != nil {
		return err
	}
	s, err := t.jobArtifact(ctx, job, sums, "", false)
	if err != nil {
		return err
	}
	return t.hasher.VerifyFile(p, s)
}
