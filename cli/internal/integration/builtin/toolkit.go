package builtin

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	nethttp "net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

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
	errIntegrity   = errors.New("builtin: integrity")
)

// The tools and the providers never see each other: they meet only here, the providers
// through service.ArtifactSource.
type Toolkit interface {
	service.Downloader
	service.Checksum
	service.Archive
	service.Artifacts
	service.Packages
	service.Files
	service.Images
	service.Commands
	service.Containers
	// Cleanup undoes what the scenario's steps started, such as its containers.
	Cleanup(ctx context.Context) error
}

type ToolkitFactory func(ws *workspace.Workspace, files service.FileState, values service.ValueState, source service.ArtifactSource) Toolkit

// downloader makes one attempt of a GET and marks the retryable errors.
// DownloadAuthorized adds the credential a package's registry resolved with it.
type downloader interface {
	Download(ctx context.Context, url string, headers []service.Header, w io.Writer) error
	DownloadAuthorized(ctx context.Context, url, authorization string, headers []service.Header, w io.Writer) error
}

type hasher interface {
	Sum(path string, alg service.Algorithm) (string, error)
	Verify(path string, alg service.Algorithm, digest string) error
	VerifyFile(path, sums string) error
}

type archiver interface {
	ShouldContain(ctx context.Context, path string, entries []service.Entry) error
	ShouldContainExactly(ctx context.Context, path string, entries []service.Entry) error
	ShouldNotContain(ctx context.Context, path string, entries []service.Entry) error
	ShouldContainEntry(ctx context.Context, path, entry string) error
	ShouldNotContainEntry(ctx context.Context, path, entry string) error
	Read(ctx context.Context, path, entry string, use func(content io.Reader) error) error
	Extract(ctx context.Context, path, entry string, w io.Writer) error
}

// resolver returns the file a coordinate names, or an error wrapping service.ErrNotFound
// while the registry does not have it.
type resolver interface {
	Resolve(ctx context.Context, coordinate string) (service.Resolved, error)
}

// imageReader wraps service.ErrNotFound for an image the registry does not have.
type imageReader interface {
	Digest(ctx context.Context, image string) (string, error)
	Labels(ctx context.Context, image string) (map[string]string, error)
}

// processRunner reports a non-zero exit as a result, not an error.
type processRunner interface {
	Run(ctx context.Context, cmd service.Command) (service.RunResult, error)
}

// containers are the scenario's, by alias; each one started is pushed on the toolkit's undo.
type containers interface {
	Run(ctx context.Context, image string, args []string) (service.RunResult, error)
	Start(ctx context.Context, alias, image string) error
	Exec(ctx context.Context, alias string, args []string) (service.RunResult, error)
}

// newToolkitFactory builds the tools once; each scenario's Toolkit shares them, and has
// containers and an archiver of its own, as the archiver remembers what it checked.
func newToolkitFactory(cfg config.Configuration, build config.BuildInfo, hc *nethttp.Client, log *zap.Logger) (ToolkitFactory, error) {
	host := cfg.Host
	d, err := http.New(cfg.HTTP, cfg.Repository.Token, cfg.Registries.Maven.Server, hc, host.Netrc, host.MavenSettings)
	if err != nil {
		return nil, err
	}
	npmRegistry, err := npm.New(cfg.Registries.Npm, cfg.HTTP.Servers, d, log, host.Npmrc, host.Pnpmrc, host.Yarnrc, host.YarnrcYML)
	if err != nil {
		return nil, err
	}
	reader, err := image.New(hc.Transport, cfg.Registries.Container.Platform)
	if err != nil {
		return nil, err
	}
	images := retryingImages{reader, cfg.Registries.Container.Retry}
	var mavenRegistry resolver
	if repository, err := d.MavenRepository(); err != nil {
		mavenRegistry = unusableResolver{err}
	} else {
		mavenRegistry = maven.New(repository, d)
	}
	registries := map[service.PackageEcosystem]registry{
		service.PackageEcosystemMaven: {resolver: retryingResolver{mavenRegistry, cfg.Registries.Maven.Retry}, pullWait: cfg.Registries.Maven.PullWait},
		service.PackageEcosystemNPM:   {resolver: retryingResolver{npmRegistry, cfg.Registries.Npm.Retry}, pullWait: cfg.Registries.Npm.PullWait},
	}
	poll := []watch.Option{watch.WithInterval(cfg.Execution.Poll.Initial, cfg.Execution.Poll.Max)}
	h, formats := checksum.New(), archiveFormats()
	r := process.New(cfg.Execution.Commands, build.EnvPrefix())
	provider, imageWait, java := cfg.Registries.Container.Provider, cfg.Registries.Container.PullWait, javaOf(cfg.Execution.Commands)
	return func(ws *workspace.Workspace, files service.FileState, values service.ValueState, source service.ArtifactSource) Toolkit {
		t := &toolkit{
			downloader: d, hasher: h, archiver: archive.New(cfg.Archive, formats...), maxSaved: int64(cfg.Archive.MaxSavedEntrySize),
			registries: registries, images: images, imageWait: imageWait, poll: poll,
			runner: r, java: java, ws: ws, files: files, values: values, source: source,
		}
		// A random id names the scenario's containers and labels them, so two runs on one
		// host never share one.
		t.containers = container.New(provider, rand.Text(), r, t.undo.Push)
		return t
	}, nil
}

// archiveFormats are zip, tar, then each compression of a tar or of one file, in the
// order they are detected.
func archiveFormats() []archive.Format {
	formats := []archive.Format{zip.Format{}, tar.Format{}, codecs.New(codecs.Gzip{}, tar.Format{})}
	for _, c := range codecs.Library() {
		formats = append(formats, codecs.New(c, tar.Format{}))
	}
	return formats
}

// unusableResolver fails every coordinate with why the registry cannot be reached, so the steps that need it
// fail and the others run.
type unusableResolver struct{ err error }

func (r unusableResolver) Resolve(context.Context, string) (service.Resolved, error) {
	return service.Resolved{}, r.err
}

type registry struct {
	resolver resolver
	pullWait time.Duration
}

type toolkit struct {
	downloader downloader
	hasher     hasher
	archiver   archiver
	// maxSaved caps an entry saved as a value, which the State holds; 0 is no limit.
	maxSaved   int64
	registries map[service.PackageEcosystem]registry
	images     imageReader
	imageWait  time.Duration
	poll       []watch.Option
	runner     processRunner
	java       string
	containers containers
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
// it at once. It probes on poll's schedule; the scenario's ctx still bounds it.
func await[T any](ctx context.Context, poll []watch.Option, wait time.Duration, probe func(context.Context) (T, error)) (T, error) {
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
	}, poll...)
	// The wait ended while the registry still did not answer.
	if err != nil && pending != nil && ctx.Err() != nil {
		return v, fmt.Errorf("%w: %w", pending, err)
	}
	return v, err
}

// absent is nil when the probe found nothing (service.ErrNotFound); what it found is
// described by exists.
func absent[T any](found T, err error, exists func(T) string) error {
	switch {
	case errors.Is(err, service.ErrNotFound):
		return nil
	case err != nil:
		return err
	default:
		return fmt.Errorf("%w: %s", expect.ErrNotMet, exists(found))
	}
}

func (t *toolkit) FileIsDownloaded(ctx context.Context, rawURL, alias string, headers []service.Header) (context.Context, error) {
	_, err := t.download(ctx, t.ws.Fetch, rawURL, alias, headers)
	return ctx, err
}

func (t *toolkit) FileIsDownloadedAgain(ctx context.Context, rawURL, alias string, headers []service.Header) (context.Context, error) {
	_, err := t.download(ctx, t.ws.FetchAgain, rawURL, alias, headers)
	return ctx, err
}

// fetchFile is workspace.Workspace's Fetch or FetchAgain.
type fetchFile func(ctx context.Context, src workspace.Source, alias string, fetch workspace.FetchFunc) (string, error)

func (t *toolkit) download(ctx context.Context, get fetchFile, rawURL, alias string, headers []service.Header) (string, error) {
	var name string
	if u, err := url.Parse(rawURL); err == nil {
		name = u.Path
	}
	return get(ctx, workspace.Source{Key: downloadKey(rawURL, headers), Name: name}, alias, func(ctx context.Context, w io.Writer) error {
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
		return t.download(ctx, t.ws.Fetch, r.URL, "", nil)
	}
	return t.files.GetFile(r.Alias)
}

func (t *toolkit) onFile(alias string, check func(path string) error) error {
	p, err := t.files.GetFile(alias)
	if err != nil {
		return err
	}
	return check(p)
}

func (t *toolkit) FileShouldHaveChecksum(_ context.Context, file string, alg service.Algorithm, digest string) error {
	return t.onFile(file, func(p string) error { return t.hasher.Verify(p, alg, digest) })
}

func (t *toolkit) FileShouldMatchChecksumFile(ctx context.Context, file string, sums service.FileRef) error {
	return t.onFile(file, t.againstSums(ctx, sums))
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

func (t *toolkit) onEntry(ctx context.Context, archive, entry string, check textCheck) error {
	return t.onFile(archive, func(p string) error {
		var failure string
		if err := t.archiver.Read(ctx, p, entry, func(content io.Reader) (err error) {
			failure, err = check(content)
			return err
		}); err != nil {
			return err
		}
		return notMet("archive "+archive+" entry "+entry, failure)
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
		var content []byte
		if err := t.archiver.Read(ctx, p, entry, func(r io.Reader) (err error) {
			content, err = readAtMost(r, t.maxSaved)
			return err
		}); err != nil {
			return err
		}
		if t.maxSaved > 0 && int64(len(content)) > t.maxSaved {
			return fmt.Errorf("builtin: archive %s entry %s: more than archive.max_saved_entry_size (%d bytes)", archive, entry, t.maxSaved)
		}
		if !utf8.Valid(content) {
			return fmt.Errorf("builtin: archive %s entry %s: not UTF-8 text", archive, entry)
		}
		return t.values.Set(key, string(content))
	})
}

// readAtMost reads r whole, or limit+1 bytes when limit is positive, so going over the limit
// shows without reading past it.
func readAtMost(r io.Reader, limit int64) ([]byte, error) {
	if limit > 0 {
		r = io.LimitReader(r, limit+1)
	}
	return io.ReadAll(r) //nolint:wrapcheck // the archive names the entry
}

// ArchiveEntryIsExtracted goes through the workspace, so the entry of one archive file is
// extracted once; archive.max_extracted_size bounds it, not the download limit.
func (t *toolkit) ArchiveEntryIsExtracted(ctx context.Context, archive, entry, alias string) (context.Context, error) {
	return ctx, t.onFile(archive, func(p string) error {
		_, err := t.ws.Extract(ctx, workspace.Source{Key: "archive:" + p + "!" + entry, Name: entry}, alias, func(ctx context.Context, w io.Writer) error {
			return t.archiver.Extract(ctx, p, entry, w)
		})
		return err
	})
}

func (t *toolkit) DownloadedArchiveShouldContain(ctx context.Context, rawURL, alias string, entries []service.Entry) error {
	p, err := t.download(ctx, t.ws.Fetch, rawURL, alias, nil)
	if err != nil {
		return err
	}
	return t.archiver.ShouldContain(ctx, p, entries)
}

func (t *toolkit) DownloadedArchiveShouldContainExactly(ctx context.Context, rawURL, alias string, entries []service.Entry) error {
	p, err := t.download(ctx, t.ws.Fetch, rawURL, alias, nil)
	if err != nil {
		return err
	}
	return t.archiver.ShouldContainExactly(ctx, p, entries)
}

// fetch refuses an artifact the service says is too large before fetching it, and checks
// the digest the service publishes on each attempt.
func (t *toolkit) fetch(ctx context.Context, get fetchFile, a service.Artifact, alias string) (string, error) {
	if limit := t.ws.MaxSize(); limit > 0 && a.Size > limit {
		return "", fmt.Errorf("%w: artifact %s is %d bytes, more than %d", workspace.ErrTooLarge, a.Name, a.Size, limit)
	}
	verify, err := sha256Verify(a)
	if err != nil {
		return "", err
	}
	return get(ctx, workspace.Source{Key: a.Key, Name: a.Name}, alias, verified(a.Fetch, a.Name, verify))
}

// sha256Verify is the check of the digest the service publishes for a, nil when it does not.
func sha256Verify(a service.Artifact) (func() (hash.Hash, []byte), error) {
	if a.Digest == "" {
		return nil, nil
	}
	alg, digest, ok := strings.Cut(a.Digest, ":")
	want, err := hex.DecodeString(digest)
	if !ok || alg != string(service.AlgorithmSHA256) || err != nil {
		return nil, fmt.Errorf("%w: %s: %q is not sha256:<hex>", errIntegrity, a.Name, a.Digest)
	}
	return func() (hash.Hash, []byte) { return service.AlgorithmSHA256.New(), want }, nil
}

// verified checks what fetch writes against verify, which starts the check of one attempt:
// the bytes go to its hash, whose sum must be want. A nil verify checks nothing.
func verified(fetch workspace.FetchFunc, name string, verify func() (hash.Hash, []byte)) workspace.FetchFunc {
	if verify == nil {
		return fetch
	}
	return func(ctx context.Context, w io.Writer) error {
		h, want := verify()
		if err := fetch(ctx, io.MultiWriter(w, h)); err != nil {
			return err
		}
		if got := h.Sum(nil); !bytes.Equal(got, want) {
			return fmt.Errorf("%w: %s: the digest is %s, the source says %s", errIntegrity, name, hex.EncodeToString(got), hex.EncodeToString(want))
		}
		return nil
	}
}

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
		p, err := t.fetch(ctx, t.ws.Fetch, a, "")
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

func (t *toolkit) workflowArtifact(ctx context.Context, get fetchFile, name, alias string) (string, error) {
	a, err := t.source.WorkflowArtifact(ctx, name)
	if err != nil {
		return "", err
	}
	return t.fetch(ctx, get, a, alias)
}

// onWorkflowArtifact fetches the artifact before it looks at anything else a step names,
// so a failure to find it is the one reported.
func (t *toolkit) onWorkflowArtifact(ctx context.Context, name string, check func(path string) error) error {
	p, err := t.workflowArtifact(ctx, t.ws.Fetch, name, "")
	if err != nil {
		return err
	}
	return check(p)
}

// againstSums checks a file against the checksum file sums, which is read after the file.
func (t *toolkit) againstSums(ctx context.Context, sums service.FileRef) func(path string) error {
	return func(p string) error {
		s, err := t.ref(ctx, sums)
		if err != nil {
			return err
		}
		return t.hasher.VerifyFile(p, s)
	}
}

func (t *toolkit) WorkflowArtifactIsDownloaded(ctx context.Context, name, alias string) (context.Context, error) {
	_, err := t.workflowArtifact(ctx, t.ws.Fetch, name, alias)
	return ctx, err
}

func (t *toolkit) WorkflowArtifactIsDownloadedAgain(ctx context.Context, name, alias string) (context.Context, error) {
	_, err := t.workflowArtifact(ctx, t.ws.FetchAgain, name, alias)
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
	return t.onWorkflowArtifact(ctx, name, t.againstSums(ctx, sums))
}

// findArtifacts is how a source finds the artifacts of the jobs a step names.
type findArtifacts func(ctx context.Context) ([]service.Artifact, error)

func (t *toolkit) artifactAt(job, path string) findArtifacts {
	return func(ctx context.Context) ([]service.Artifact, error) { return t.source.JobArtifact(ctx, job, path) }
}

func (t *toolkit) artifactsOf(job string) findArtifacts {
	return func(ctx context.Context) ([]service.Artifact, error) { return t.source.JobArtifacts(ctx, job) }
}

// one fetches the single artifact of the job, which a matrix of several refuses.
func (t *toolkit) one(ctx context.Context, get fetchFile, job string, find findArtifacts, alias string) (string, error) {
	artifacts, err := find(ctx)
	if err != nil {
		return "", err
	}
	a, err := single(job, artifacts)
	if err != nil {
		return "", err
	}
	return t.fetch(ctx, get, a, alias)
}

// onOne is onWorkflowArtifact for the single artifact of a job.
func (t *toolkit) onOne(ctx context.Context, job string, find findArtifacts, check func(path string) error) error {
	p, err := t.one(ctx, t.ws.Fetch, job, find, "")
	if err != nil {
		return err
	}
	return check(p)
}

// every checks each artifact of the job, so a matrix is checked member by member.
func (t *toolkit) every(ctx context.Context, find findArtifacts, check func(path string) error) error {
	artifacts, err := find(ctx)
	if err != nil {
		return err
	}
	return t.each(ctx, artifacts, check)
}

func (t *toolkit) JobArtifactIsDownloaded(ctx context.Context, job, path, alias string) (context.Context, error) {
	_, err := t.one(ctx, t.ws.Fetch, job, t.artifactAt(job, path), alias)
	return ctx, err
}

func (t *toolkit) JobArtifactIsDownloadedAgain(ctx context.Context, job, path, alias string) (context.Context, error) {
	_, err := t.one(ctx, t.ws.FetchAgain, job, t.artifactAt(job, path), alias)
	return ctx, err
}

func (t *toolkit) JobArtifactsAreDownloaded(ctx context.Context, job, alias string) (context.Context, error) {
	_, err := t.one(ctx, t.ws.Fetch, job, t.artifactsOf(job), alias)
	return ctx, err
}

func (t *toolkit) JobArtifactsAreDownloadedAgain(ctx context.Context, job, alias string) (context.Context, error) {
	_, err := t.one(ctx, t.ws.FetchAgain, job, t.artifactsOf(job), alias)
	return ctx, err
}

func (t *toolkit) JobArtifactShouldContain(ctx context.Context, job, path string, entries []service.Entry) error {
	return t.every(ctx, t.artifactAt(job, path), func(p string) error { return t.archiver.ShouldContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactShouldContainExactly(ctx context.Context, job, path string, entries []service.Entry) error {
	return t.every(ctx, t.artifactAt(job, path), func(p string) error { return t.archiver.ShouldContainExactly(ctx, p, entries) })
}

func (t *toolkit) JobArtifactShouldNotContain(ctx context.Context, job, path string, entries []service.Entry) error {
	return t.every(ctx, t.artifactAt(job, path), func(p string) error { return t.archiver.ShouldNotContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactsShouldContain(ctx context.Context, job string, entries []service.Entry) error {
	return t.every(ctx, t.artifactsOf(job), func(p string) error { return t.archiver.ShouldContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactsShouldContainExactly(ctx context.Context, job string, entries []service.Entry) error {
	return t.every(ctx, t.artifactsOf(job), func(p string) error { return t.archiver.ShouldContainExactly(ctx, p, entries) })
}

func (t *toolkit) JobArtifactsShouldNotContain(ctx context.Context, job string, entries []service.Entry) error {
	return t.every(ctx, t.artifactsOf(job), func(p string) error { return t.archiver.ShouldNotContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactShouldHaveChecksum(ctx context.Context, job, path string, alg service.Algorithm, digest string) error {
	return t.onOne(ctx, job, t.artifactAt(job, path), func(p string) error { return t.hasher.Verify(p, alg, digest) })
}

func (t *toolkit) JobArtifactShouldMatchChecksumFile(ctx context.Context, job, path string, sums service.FileRef) error {
	return t.onOne(ctx, job, t.artifactAt(job, path), t.againstSums(ctx, sums))
}

func (t *toolkit) JobArtifactShouldMatchChecksumArtifact(ctx context.Context, job, path, sums string) error {
	return t.onOne(ctx, job, t.artifactAt(job, path), func(p string) error {
		s, err := t.one(ctx, t.ws.Fetch, job, t.artifactAt(job, sums), "")
		if err != nil {
			return err
		}
		return t.hasher.VerifyFile(p, s)
	})
}
