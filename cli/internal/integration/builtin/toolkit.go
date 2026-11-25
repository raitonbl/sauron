package builtin

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	nethttp "net/http"
	"time"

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
	v, err := watch.Until(ctx, func(ctx context.Context) (T, error) {
		v, err := probe(ctx)
		if errors.Is(err, service.ErrNotFound) || errors.Is(err, workspace.ErrRetryable) {
			pending = err
			return v, watch.NotYet(err.Error())
		}
		return v, err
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
