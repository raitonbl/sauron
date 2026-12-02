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

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"
	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/archive"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/archive/codecs"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/archive/tar"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/archive/zip"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/checksum"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/container"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/http"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/image"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/maven"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/npm"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/process"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
	"github.com/raitonbl/sauron/cli/pkg/procgroup"
)

// The tools and the providers never see each other: they meet only here, the providers
// through service.ArtifactSource.
type Toolkit interface {
	service.Downloader
	service.Checksums
	service.Archives
	service.Artifacts
	service.Packages
	service.Files
	service.Images
	service.Commands
	service.Containers
	// Undoes what the scenario's steps started, such as its containers.
	Cleanup(ctx context.Context) error
}

type ToolkitFactory func(ws *workspace.Workspace, files service.FileState, values service.ValueState, source service.ArtifactSource) Toolkit

// One attempt per call, with retryable errors marked; DownloadAuthorized adds the registry's resolved credential.
type downloader interface {
	Download(ctx context.Context, url string, headers []service.Header, w io.Writer) error
	DownloadAuthorized(ctx context.Context, url, authorization string, headers []service.Header, w io.Writer) error
}

type hasher interface {
	Sum(path string, alg service.Algorithm) (string, error)
	Verify(path string, alg service.Algorithm, digest string) error
	VerifyAgainstChecksumFile(path, checksumFile string) error
}

type archiver interface {
	ShouldContain(ctx context.Context, path string, entries []service.EntryRow) error
	ShouldContainExactly(ctx context.Context, path string, entries []service.EntryRow) error
	ShouldNotContain(ctx context.Context, path string, entries []service.EntryRow) error
	ShouldContainEntry(ctx context.Context, path, entry string) error
	ShouldNotContainEntry(ctx context.Context, path, entry string) error
	Read(ctx context.Context, path, entry string, use func(content io.Reader) error) error
	Extract(ctx context.Context, path, entry string, w io.Writer) error
}

// Returns the file a coordinate names, or an error wrapping service.ErrNotFound while the registry
// does not have it.
type resolver interface {
	Resolve(ctx context.Context, coordinate string) (service.ResolvedPackage, error)
}

// Wraps service.ErrNotFound for an image the registry does not have.
type imageReader interface {
	Digest(ctx context.Context, image string) (string, error)
	Labels(ctx context.Context, image string) (map[string]string, error)
}

// Reports a non-zero exit as a result, not an error.
type processRunner interface {
	Run(ctx context.Context, cmd service.Command) (service.CommandResult, error)
}

// The scenario's containers, by alias; each one started is pushed on the toolkit's undo.
type containers interface {
	Run(ctx context.Context, image string, args []string) (service.CommandResult, error)
	Start(ctx context.Context, alias, image string) error
	Exec(ctx context.Context, alias string, args []string) (service.CommandResult, error)
}

// Tools are shared; containers and the archiver are per scenario, as the archiver remembers what it checked.
func newToolkitFactory(cfg config.Configuration, build config.BuildInfo, hc *nethttp.Client, groups *procgroup.Registry, log *zap.Logger) (ToolkitFactory, error) {
	host := cfg.HostFiles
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
	images := retryingImageReader{reader, cfg.Registries.Container.Retry}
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
	poll := []watch.Option{watch.WithInterval(cfg.Execution.Poll.Initial, cfg.Execution.Poll.Max), watchProgress(log, "the registry")}
	h, formats := checksum.New(), archiveFormats()
	r := process.New(cfg.Execution.Commands, build.EnvPrefix(), groups)
	provider, imageWait, java := cfg.Registries.Container.Provider, cfg.Registries.Container.PullWait, javaBinaryFor(cfg.Execution.Commands)
	return func(ws *workspace.Workspace, files service.FileState, values service.ValueState, source service.ArtifactSource) Toolkit {
		t := &toolkit{
			downloader: d, hasher: h, archiver: archive.New(cfg.Archive, formats...), maxSavedEntrySize: int64(cfg.Archive.MaxSavedEntrySize),
			registries: registries, images: images, imagePullWait: imageWait, poll: poll,
			runner: r, javaBinary: java, ws: ws, files: files, values: values, source: source,
		}
		// A random id names the scenario's containers and labels them, so two runs on one
		// host never share one.
		t.containers = container.New(provider, rand.Text(), r, t.undo.Push)
		return t
	}, nil
}

// Defers a registry's configuration error to the steps that need it, so the others run.
type unusableResolver struct{ err error }

func (r unusableResolver) Resolve(context.Context, string) (service.ResolvedPackage, error) {
	return service.ResolvedPackage{}, r.err
}

type registry struct {
	resolver resolver
	pullWait time.Duration
}

type toolkit struct {
	downloader downloader
	hasher     hasher
	archiver   archiver
	// 0 is no limit.
	maxSavedEntrySize int64
	registries        map[service.PackageEcosystem]registry
	images            imageReader
	imagePullWait     time.Duration
	poll              []watch.Option
	runner            processRunner
	javaBinary        string
	containers        containers
	ws                *workspace.Workspace
	files             service.FileState
	values            service.ValueState
	source            service.ArtifactSource
	undo              lifecycle.UndoStack
	// nil before the first run and after a failed one.
	lastCommandResult *service.CommandResult
}

func (t *toolkit) Cleanup(ctx context.Context) error {
	return t.undo.Run(ctx, lifecycle.UndoOptions{})
}

// Detection order: zip, tar, then each compression of a tar or of one file.
func archiveFormats() []archive.Format {
	formats := []archive.Format{zip.Format{}, tar.Format{}, codecs.New(codecs.Gzip{}, tar.Format{})}
	for _, c := range codecs.MholtCodecs() {
		formats = append(formats, codecs.New(c, tar.Format{}))
	}
	return formats
}

// Probes once when wait is 0, else on poll's schedule for at most wait. Only service.ErrNotFound and
// workspace.ErrRetryable keep it waiting; any other failure ends it at once.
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

func expectNotFound[T any](found T, err error, describeFound func(T) string) error {
	switch {
	case errors.Is(err, service.ErrNotFound):
		return nil
	case err != nil:
		return err
	default:
		return &step.MismatchError{Expected: "absent", Actual: "present", Err: fmt.Errorf("%w: %s", expect.ErrNotMet, describeFound(found))}
	}
}
