package builtin

import (
	"bytes"
	"context"
	"crypto/rand"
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
	"time"
	"unicode/utf8"

	"github.com/spf13/afero"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive/codecs"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive/tar"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive/zip"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/checksum"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/container"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/http"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/image"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/maven"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/npm"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/process"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
	"github.com/delfimarime/sauron/plugin-sdk/pkg/watch"
)

var (
	errSeveralJobs = errors.New("builtin: a download or a checksum needs one job, not a matrix")
	errDigest      = errors.New("builtin: artifact digest")
)

// Toolkit is a scenario's built-in tools. The tools (http, checksum, archive, maven, npm,
// image, process, container) and the providers never see each other: they meet only
// here, the providers through service.ArtifactSource.
type Toolkit interface {
	service.Downloader
	service.Checksum
	service.Archive
	service.Artifacts
	service.Packages
	service.Files
	service.Images
	service.Runs
	service.Containers
	// Cleanup undoes what the scenario's steps started, such as its containers.
	Cleanup(ctx context.Context) error
}

// ToolkitFactory builds a scenario's Toolkit on its workspace, its State and its Driver.
type ToolkitFactory func(ws *workspace.Workspace, files service.FileState, values service.ValueState, source service.ArtifactSource) Toolkit

// downloader is builtin/http: one attempt of a GET, retryable errors marked.
// DownloadAuthorized adds the credential a package's registry resolved with it.
type downloader interface {
	Download(ctx context.Context, url string, headers []service.Header, w io.Writer) error
	DownloadAuthorized(ctx context.Context, url, authorization string, headers []service.Header, w io.Writer) error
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

// resolver is builtin/maven and builtin/npm, chosen by the package sentence's ecosystem:
// the file a coordinate names, or an error wrapping service.ErrNotFound while the
// registry does not have it.
type resolver interface {
	Resolve(ctx context.Context, coordinate string) (service.Resolved, error)
}

// imageReader is builtin/image. An image the registry does not have wraps
// service.ErrNotFound.
type imageReader interface {
	Digest(ctx context.Context, image string) (string, error)
	Labels(ctx context.Context, image string) (map[string]string, error)
}

// runner is builtin/process. A non-zero exit is a result, not an error.
type runner interface {
	Run(ctx context.Context, cmd service.Command) (service.RunResult, error)
}

// containers is builtin/container for one scenario: containers by alias, each one it
// starts pushed on the toolkit's undo.
type containers interface {
	Run(ctx context.Context, alias, image string, args []string) (service.RunResult, error)
	Start(ctx context.Context, alias, image string) error
	Exec(ctx context.Context, alias string, args []string) (service.RunResult, error)
}

// newToolkitFactory builds the tools once; each scenario's Toolkit shares them, and has
// containers of its own.
func newToolkitFactory(cfg config.Configuration, build config.BuildInfo, hc *nethttp.Client, fs afero.Fs, log *zap.Logger) (ToolkitFactory, error) {
	d, err := http.New(cfg, hc, fs)
	if err != nil {
		return nil, err
	}
	npmRegistry, err := npm.New(cfg.Registries.Npm, cfg.HTTP.Servers, d, fs, log)
	if err != nil {
		return nil, err
	}
	images, err := image.New(hc.Transport, cfg.Registries.Container.Platform)
	if err != nil {
		return nil, err
	}
	registries := map[service.Ecosystem]registry{
		service.EcosystemMaven: {resolver: maven.New(d.MavenRepository(), d), pullWait: cfg.Registries.Maven.PullWait},
		service.EcosystemNPM:   {resolver: npmRegistry, pullWait: cfg.Registries.Npm.PullWait},
	}
	h, a := checksum.New(), newArchiver(cfg.Archive)
	r := process.New(cfg.Execution.Commands, build.EnvPrefix())
	provider, imageWait, java := cfg.Registries.Container.Provider, cfg.Registries.Container.PullWait, javaOf(cfg.Execution.Commands)
	maxSize := int64(cfg.HTTP.Download.MaxSize)
	return func(ws *workspace.Workspace, files service.FileState, values service.ValueState, source service.ArtifactSource) Toolkit {
		t := &toolkit{
			downloader: d, hasher: h, archiver: a, registries: registries, images: images, imageWait: imageWait,
			runner: r, java: java, maxSize: maxSize, ws: ws, files: files, values: values, source: source,
		}
		// A random id names the scenario's containers and labels them, so two runs on one
		// host never share one.
		t.containers = container.New(provider, rand.Text(), r, t.undo.Push)
		return t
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

// registry is the resolver of an ecosystem's packages and how long one is waited for.
type registry struct {
	resolver resolver
	pullWait time.Duration
}

type toolkit struct {
	downloader downloader
	hasher     hasher
	archiver   archiver
	registries map[service.Ecosystem]registry
	images     imageReader
	imageWait  time.Duration
	runner     runner
	// java is the program a jar runs with.
	java       string
	containers containers
	maxSize    int64
	ws         *workspace.Workspace
	files      service.FileState
	values     service.ValueState
	source     service.ArtifactSource
	undo       lifecycle.Undo
	// last is the result of the latest run, nil before the first or after one that failed.
	last *service.RunResult
}

func (t *toolkit) Cleanup(ctx context.Context) error {
	return t.undo.Run(ctx, lifecycle.UndoOptions{})
}

// await calls probe until it finds what it reads, for at most wait, or once when wait is
// 0. It keeps waiting while the registry does not have it (service.ErrNotFound) or fails
// in a way another attempt may not meet (workspace.ErrRetryable); any other failure ends
// it at once. The scenario's ctx still bounds it.
func await[T any](ctx context.Context, wait time.Duration, probe func(context.Context) (T, error)) (T, error) {
	if wait <= 0 {
		return probe(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	var pending error
	v, err := watch.Until(ctx, func(ctx context.Context) (T, bool, error) {
		v, err := probe(ctx)
		if errors.Is(err, service.ErrNotFound) || errors.Is(err, workspace.ErrRetryable) {
			pending = err
			return v, false, nil
		}
		return v, err == nil, err
	})
	// The wait ended while the registry still did not answer.
	if err != nil && pending != nil && ctx.Err() != nil {
		return v, fmt.Errorf("%w: %w", pending, err)
	}
	return v, err
}

// A textCheck says what content fails to do, "" when it holds.
type textCheck func(content []byte) string

func contains(text string) textCheck {
	return func(content []byte) string {
		if bytes.Contains(content, []byte(text)) {
			return ""
		}
		return fmt.Sprintf("does not contain %q", text)
	}
}

func notContains(text string) textCheck {
	return func(content []byte) string {
		if !bytes.Contains(content, []byte(text)) {
			return ""
		}
		return fmt.Sprintf("contains %q", text)
	}
}

func matches(re *regexp.Regexp) textCheck {
	return func(content []byte) string {
		if re.Match(content) {
			return ""
		}
		return "does not match `" + re.String() + "`"
	}
}

func notMatches(re *regexp.Regexp) textCheck {
	return func(content []byte) string {
		if !re.Match(content) {
			return ""
		}
		return "matches `" + re.String() + "`"
	}
}

// checkText fails, as an expectation not met, when content fails check; what names it.
func checkText(what string, content []byte, check textCheck) error {
	if failure := check(content); failure != "" {
		return fmt.Errorf("%w: %s %s", expect.ErrNotMet, what, failure)
	}
	return nil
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

// onEntry checks the content of entry.
func (t *toolkit) onEntry(ctx context.Context, archive, entry string, check textCheck) error {
	return t.onFile(archive, func(p string) error {
		content, err := t.archiver.Read(ctx, p, entry)
		if err != nil {
			return err
		}
		return checkText("archive "+archive+" entry "+entry, content, check)
	})
}

func (t *toolkit) ArchiveEntryShouldContain(ctx context.Context, archive, entry, text string) error {
	return t.onEntry(ctx, archive, entry, contains(text))
}

func (t *toolkit) ArchiveEntryShouldNotContain(ctx context.Context, archive, entry, text string) error {
	return t.onEntry(ctx, archive, entry, notContains(text))
}

func (t *toolkit) ArchiveEntryShouldMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error {
	return t.onEntry(ctx, archive, entry, matches(re))
}

func (t *toolkit) ArchiveEntryShouldNotMatch(ctx context.Context, archive, entry string, re *regexp.Regexp) error {
	return t.onEntry(ctx, archive, entry, notMatches(re))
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
