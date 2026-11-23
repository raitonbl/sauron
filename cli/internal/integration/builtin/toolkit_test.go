package builtin

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/container"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/image"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/maven"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/npm"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/process"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

const appURL = "https://nexus.local/releases/app.zip"

var errBoom = errors.New("boom")

// toolkitMocks are the tools and the artifact source of a test toolkit.
type toolkitMocks struct {
	downloader *MockBasedDownloader
	hasher     *MockBasedHasher
	archiver   *MockBasedArchiver
	source     *servicemock.MockBasedArtifactSource
	maven, npm *MockBasedResolver
	images     *MockBasedImageReader
	runner     *MockBasedRunner
	containers *MockBasedContainers
}

// toolkitCase is a case of the toolkit's tests: setup sets the mocks' expectations and
// the scenario's files, act calls the toolkit, check looks at the State afterwards.
type toolkitCase struct {
	name    string
	maxSize int64
	// pullWait is every registry's.
	pullWait time.Duration
	setup    func(m toolkitMocks, s *runtime.State)
	act      func(ctx context.Context, tk *toolkit) error
	wantErr  error
	wantMsg  string
	check    func(t *testing.T, s *runtime.State)
}

// run runs each case on a toolkit of mocks and a scenario's open State, in a folder of
// its own. Each case runs in a synctest bubble, so a wait takes no real time.
func run(t *testing.T, tests []toolkitCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { synctest.Test(t, func(t *testing.T) { runCase(t, tt) }) })
	}
}

func runCase(t *testing.T, tt toolkitCase) {
	t.Helper()
	// Arrange
	s := openState(t)
	s.WithDir(t.TempDir())
	m := toolkitMocks{
		&MockBasedDownloader{}, &MockBasedHasher{}, &MockBasedArchiver{}, &servicemock.MockBasedArtifactSource{},
		&MockBasedResolver{}, &MockBasedResolver{}, &MockBasedImageReader{}, &MockBasedRunner{}, &MockBasedContainers{},
	}
	if tt.setup != nil {
		tt.setup(m, s)
	}
	tk := &toolkit{
		downloader: m.downloader, hasher: m.hasher, archiver: m.archiver, maxSize: tt.maxSize,
		registries: map[service.Ecosystem]registry{
			service.EcosystemMaven: {resolver: m.maven, pullWait: tt.pullWait},
			service.EcosystemNPM:   {resolver: m.npm, pullWait: tt.pullWait},
		},
		images: m.images, imageWait: tt.pullWait, runner: m.runner, containers: m.containers, java: "java",
		ws: workspace.New(s, workspace.Options{MaxAttempts: 1}), files: s, values: s, source: m.source,
	}

	// Act
	err := tt.act(t.Context(), tk)

	// Assert
	mock.AssertExpectationsForObjects(t, m.downloader, m.hasher, m.archiver, m.source, m.maven, m.npm, m.images, m.runner, m.containers)
	switch {
	case tt.wantErr != nil:
		require.ErrorIs(t, err, tt.wantErr)
	case tt.wantMsg == "":
		require.NoError(t, err)
	}
	if tt.wantMsg != "" {
		assert.EqualError(t, err, tt.wantMsg)
	}
	if tt.check != nil {
		tt.check(t, s)
	}
}

// scenarioFile writes content as the scenario file alias and returns its path.
func scenarioFile(s *runtime.State, alias, content string) string {
	p := filepath.Join(s.Dir(), alias)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		panic(err)
	}
	if err := s.SetFile(alias, p); err != nil {
		panic(err)
	}
	return p
}

// fetched is the path of the n-th file the workspace of s fetched, named name.
func fetched(s *runtime.State, n, name string) string {
	return filepath.Join(s.Dir(), "files", n, name)
}

// writes is a mock's Run that writes content to its argument i, an io.Writer.
func writes(content string, i int) func(mock.Arguments) {
	return func(args mock.Arguments) {
		_, _ = io.WriteString(args.Get(i).(io.Writer), content) //nolint:forcetypeassert // the tools write to an io.Writer
	}
}

// artifact is an artifact keyed key, named name, whose content is content.
func artifact(key, name, content string) service.Artifact {
	return service.Artifact{Key: key, Name: name, Fetch: func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, content)
		return err
	}}
}

// hasFile checks alias names a file at want, holding content.
func hasFile(alias, want func(s *runtime.State) string, content string) func(t *testing.T, s *runtime.State) {
	return func(t *testing.T, s *runtime.State) {
		got, err := s.GetFile(alias(s))
		require.NoError(t, err)
		assert.Equal(t, want(s), got)
		data, err := os.ReadFile(got)
		require.NoError(t, err)
		assert.Equal(t, content, string(data))
	}
}

// named is f's alias, whatever the State.
func named(alias string) func(*runtime.State) string {
	return func(*runtime.State) string { return alias }
}

// at is the path of the n-th fetched file, named name.
func at(n, name string) func(*runtime.State) string {
	return func(s *runtime.State) string { return fetched(s, n, name) }
}

// noFile checks alias names nothing.
func noFile(alias string) func(t *testing.T, s *runtime.State) {
	return func(t *testing.T, s *runtime.State) {
		_, err := s.GetFile(alias)
		assert.ErrorIs(t, err, step.ErrNoFile)
	}
}

func TestToolkitDownloader(t *testing.T) {
	run(t, []toolkitCase{
		{
			name: "downloaded as its alias, once for the same URL and headers in any order",
			setup: func(m toolkitMocks, _ *runtime.State) {
				headers := []service.Header{{Name: "Accept", Value: "application/zip"}, {Name: "X-Trace", Value: "1"}}
				m.downloader.On("Download", mock.Anything, appURL, headers, mock.Anything).Run(writes("zip", 3)).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.FileIsDownloaded(ctx, appURL, "app", []service.Header{{Name: "Accept", Value: "application/zip"}, {Name: "X-Trace", Value: "1"}}); err != nil {
					return err
				}
				_, err := tk.FileIsDownloaded(ctx, appURL, "same", []service.Header{{Name: "x-trace", Value: "1"}, {Name: "accept", Value: "application/zip"}})
				return err
			},
			check: func(t *testing.T, s *runtime.State) {
				hasFile(named("app"), at("1", "app.zip"), "zip")(t, s)
				hasFile(named("same"), at("1", "app.zip"), "zip")(t, s)
			},
		},
		{
			name: "again downloads into a new file",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.downloader.On("Download", mock.Anything, appURL, []service.Header(nil), mock.Anything).Run(writes("zip", 3)).Return(nil).Twice()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.FileIsDownloaded(ctx, appURL, "app", nil); err != nil {
					return err
				}
				_, err := tk.FileIsDownloadedAgain(ctx, appURL, "app", nil)
				return err
			},
			check: hasFile(named("app"), at("2", "app.zip"), "zip"),
		},
		{
			name: "other headers are another download",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.downloader.On("Download", mock.Anything, appURL, mock.Anything, mock.Anything).Run(writes("zip", 3)).Return(nil).Twice()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.FileIsDownloaded(ctx, appURL, "app", []service.Header{{Name: "Accept", Value: "a"}}); err != nil {
					return err
				}
				_, err := tk.FileIsDownloaded(ctx, appURL, "app", []service.Header{{Name: "Accept", Value: "b"}})
				return err
			},
			check: hasFile(named("app"), at("2", "app.zip"), "zip"),
		},
		{
			name: "a URL with no path is a file all the same",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.downloader.On("Download", mock.Anything, "https://nexus.local", mock.Anything, mock.Anything).Run(writes("x", 3)).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.FileIsDownloaded(ctx, "https://nexus.local", "root", nil)
				return err
			},
			check: hasFile(named("root"), at("1", "file"), "x"),
		},
		{
			name: "a failed download names nothing",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.downloader.On("Download", mock.Anything, appURL, mock.Anything, mock.Anything).Return(errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.FileIsDownloaded(ctx, appURL, "app", nil)
				return err
			},
			wantErr: errBoom,
			check:   noFile("app"),
		},
	})
}

func TestToolkitChecksum(t *testing.T) {
	run(t, []toolkitCase{
		{
			name: "a file's checksum",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.hasher.On("Verify", scenarioFile(s, "app", "zip"), service.AlgorithmSHA256, "abc").Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldHaveChecksum(ctx, "app", service.AlgorithmSHA256, "abc")
			},
		},
		{
			name: "a checksum that differs",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.hasher.On("Verify", scenarioFile(s, "app", "zip"), service.AlgorithmMD5, "abc").Return(expect.ErrNotMet).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldHaveChecksum(ctx, "app", service.AlgorithmMD5, "abc")
			},
			wantErr: expect.ErrNotMet,
		},
		{
			name: "a file the scenario has not named",
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldHaveChecksum(ctx, "app", service.AlgorithmSHA256, "abc")
			},
			wantErr: step.ErrNoFile,
		},
		{
			name: "a checksum file named by its alias",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.hasher.On("VerifyFile", scenarioFile(s, "app", "zip"), scenarioFile(s, "sums", "abc  app.zip")).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldMatchChecksumFile(ctx, "app", service.FileRef{Alias: "sums"})
			},
		},
		{
			name: "a checksum file named by its URL, downloaded",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.downloader.On("Download", mock.Anything, appURL+".sha256", []service.Header(nil), mock.Anything).Run(writes("abc", 3)).Return(nil).Once()
				m.hasher.On("VerifyFile", scenarioFile(s, "app", "zip"), fetched(s, "1", "app.zip.sha256")).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldMatchChecksumFile(ctx, "app", service.FileRef{URL: appURL + ".sha256"})
			},
		},
		{
			name: "a checksum file the scenario has not named",
			setup: func(_ toolkitMocks, s *runtime.State) {
				scenarioFile(s, "app", "zip")
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldMatchChecksumFile(ctx, "app", service.FileRef{Alias: "sums"})
			},
			wantErr: step.ErrNoFile,
		},
		{
			name: "a checksum saved as a value",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.hasher.On("Sum", scenarioFile(s, "app", "zip"), service.AlgorithmSHA512).Return("abc", nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ChecksumIsSaved(ctx, service.AlgorithmSHA512, "app", "digest")
				return err
			},
			check: func(t *testing.T, s *runtime.State) {
				var got string
				require.NoError(t, s.Get("digest", &got))
				assert.Equal(t, "abc", got)
			},
		},
		{
			name: "a checksum that cannot be taken",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.hasher.On("Sum", scenarioFile(s, "app", "zip"), service.AlgorithmSHA1).Return("", errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ChecksumIsSaved(ctx, service.AlgorithmSHA1, "app", "digest")
				return err
			},
			wantErr: errBoom,
		},
	})
}

func TestToolkitArchive(t *testing.T) {
	entries := []service.Entry{{SHA256: "abc"}}
	readme := func(content string) func(m toolkitMocks, s *runtime.State) {
		return func(m toolkitMocks, s *runtime.State) {
			m.archiver.On("Read", mock.Anything, scenarioFile(s, "dist", "zip"), "README.md").Return([]byte(content), nil).Once()
		}
	}
	run(t, []toolkitCase{
		{
			name: "an entry the archive has",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.archiver.On("ShouldContainEntry", mock.Anything, scenarioFile(s, "dist", "zip"), "bin/app").Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ArchiveShouldContainEntry(ctx, "dist", "bin/app")
			},
		},
		{
			name: "an entry the archive must not have",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.archiver.On("ShouldNotContainEntry", mock.Anything, scenarioFile(s, "dist", "zip"), "bin/app").Return(expect.ErrNotMet).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ArchiveShouldNotContainEntry(ctx, "dist", "bin/app")
			},
			wantErr: expect.ErrNotMet,
		},
		{
			name: "entries the archive has",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.archiver.On("ShouldContain", mock.Anything, scenarioFile(s, "dist", "zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error { return tk.ArchiveShouldContain(ctx, "dist", entries) },
		},
		{
			name: "the entries the archive has, exactly",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.archiver.On("ShouldContainExactly", mock.Anything, scenarioFile(s, "dist", "zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ArchiveShouldContainExactly(ctx, "dist", entries)
			},
		},
		{
			name: "entries the archive must not have",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.archiver.On("ShouldNotContain", mock.Anything, scenarioFile(s, "dist", "zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error { return tk.ArchiveShouldNotContain(ctx, "dist", entries) },
		},
		{
			name:    "an archive the scenario has not named",
			act:     func(ctx context.Context, tk *toolkit) error { return tk.ArchiveShouldContain(ctx, "dist", entries) },
			wantErr: step.ErrNoFile,
		},
		{
			name:  "an entry that contains the text",
			setup: readme("# Sauron"),
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ArchiveEntryShouldContain(ctx, "dist", "README.md", "Sauron")
			},
		},
		{
			name:  "an entry that does not contain the text",
			setup: readme("# Hecate"),
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ArchiveEntryShouldContain(ctx, "dist", "README.md", "Sauron")
			},
			wantErr: expect.ErrNotMet,
			wantMsg: `expectation not met: archive dist entry README.md does not contain "Sauron"`,
		},
		{
			name:  "an entry without the text",
			setup: readme("# Hecate"),
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ArchiveEntryShouldNotContain(ctx, "dist", "README.md", "Sauron")
			},
		},
		{
			name:  "an entry that contains the text it must not",
			setup: readme("# Sauron"),
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ArchiveEntryShouldNotContain(ctx, "dist", "README.md", "Sauron")
			},
			wantErr: expect.ErrNotMet,
			wantMsg: `expectation not met: archive dist entry README.md contains "Sauron"`,
		},
		{
			name:  "an entry that matches",
			setup: readme("version: 1.4.0"),
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ArchiveEntryShouldMatch(ctx, "dist", "README.md", regexp.MustCompile(`\d+\.\d+\.\d+`))
			},
		},
		{
			name:  "an entry that does not match",
			setup: readme("version: next"),
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ArchiveEntryShouldMatch(ctx, "dist", "README.md", regexp.MustCompile(`\d+`))
			},
			wantErr: expect.ErrNotMet,
			wantMsg: "expectation not met: archive dist entry README.md does not match `\\d+`",
		},
		{
			name:  "an entry that does not match, as it must not",
			setup: readme("version: next"),
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ArchiveEntryShouldNotMatch(ctx, "dist", "README.md", regexp.MustCompile(`\d+`))
			},
		},
		{
			name:  "an entry that matches what it must not",
			setup: readme("version: 1"),
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ArchiveEntryShouldNotMatch(ctx, "dist", "README.md", regexp.MustCompile(`\d+`))
			},
			wantErr: expect.ErrNotMet,
			wantMsg: "expectation not met: archive dist entry README.md matches `\\d+`",
		},
		{
			name: "an entry that cannot be read",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.archiver.On("Read", mock.Anything, scenarioFile(s, "dist", "zip"), "README.md").Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ArchiveEntryShouldContain(ctx, "dist", "README.md", "x")
			},
			wantErr: errBoom,
		},
		{
			name:  "an entry saved as a value",
			setup: readme("1.4.0"),
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ArchiveEntryIsSaved(ctx, "dist", "README.md", "version")
				return err
			},
			check: func(t *testing.T, s *runtime.State) {
				var got string
				require.NoError(t, s.Get("version", &got))
				assert.Equal(t, "1.4.0", got)
			},
		},
		{
			name:  "an entry that is not text is not saved",
			setup: readme("\xff\xfe"),
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ArchiveEntryIsSaved(ctx, "dist", "README.md", "version")
				return err
			},
			wantMsg: "builtin: archive dist entry README.md: not UTF-8 text",
		},
		{
			name: "an entry extracted as a scenario file",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.archiver.On("Extract", mock.Anything, scenarioFile(s, "dist", "zip"), "config/app.yaml", mock.Anything).Run(writes("replicas: 2", 3)).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ArchiveEntryIsExtracted(ctx, "dist", "config/app.yaml", "conf")
				return err
			},
			check: hasFile(named("conf"), at("1", "app.yaml"), "replicas: 2"),
		},
		{
			name: "an entry that cannot be extracted",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.archiver.On("Extract", mock.Anything, scenarioFile(s, "dist", "zip"), "app.yaml", mock.Anything).Return(errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ArchiveEntryIsExtracted(ctx, "dist", "app.yaml", "conf")
				return err
			},
			wantErr: errBoom,
			check:   noFile("conf"),
		},
		{
			name: "a downloaded file's entries",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.downloader.On("Download", mock.Anything, appURL, []service.Header(nil), mock.Anything).Run(writes("zip", 3)).Return(nil).Once()
				m.archiver.On("ShouldContain", mock.Anything, fetched(s, "1", "app.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.DownloadedArchiveShouldContain(ctx, appURL, "app", entries)
			},
			check: hasFile(named("app"), at("1", "app.zip"), "zip"),
		},
		{
			name: "a downloaded file's entries, exactly",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.downloader.On("Download", mock.Anything, appURL, []service.Header(nil), mock.Anything).Run(writes("zip", 3)).Return(nil).Once()
				m.archiver.On("ShouldContainExactly", mock.Anything, fetched(s, "1", "app.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.DownloadedArchiveShouldContainExactly(ctx, appURL, "app", entries)
			},
		},
		{
			name: "a file that cannot be downloaded is not checked",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.downloader.On("Download", mock.Anything, appURL, []service.Header(nil), mock.Anything).Return(errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.DownloadedArchiveShouldContain(ctx, appURL, "app", entries)
			},
			wantErr: errBoom,
		},
	})
}

func TestToolkitWorkflowArtifacts(t *testing.T) {
	entries := []service.Entry{{SHA256: "abc"}}
	report := artifact("github:artifact/7", "report.zip", "zip")
	sum := sha256.Sum256([]byte("zip"))
	digest := "sha256:" + hex.EncodeToString(sum[:])
	reportArtifact := func(times int) func(m toolkitMocks, s *runtime.State) {
		return func(m toolkitMocks, _ *runtime.State) {
			m.source.On("WorkflowArtifact", mock.Anything, "report").Return(report, nil).Times(times)
		}
	}
	run(t, []toolkitCase{
		{
			name:  "downloaded as its alias, and fetched once for every later use",
			setup: reportArtifact(2),
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report"); err != nil {
					return err
				}
				_, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "again")
				return err
			},
			check: func(t *testing.T, s *runtime.State) {
				hasFile(named("report"), at("1", "report.zip"), "zip")(t, s)
				hasFile(named("again"), at("1", "report.zip"), "zip")(t, s)
			},
		},
		{
			name:  "downloaded again into a new file",
			setup: reportArtifact(2),
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report"); err != nil {
					return err
				}
				_, err := tk.WorkflowArtifactIsDownloadedAgain(ctx, "report", "report")
				return err
			},
			check: hasFile(named("report"), at("2", "report.zip"), "zip"),
		},
		{
			name:    "an artifact over the size limit is refused before it is fetched",
			maxSize: 10,
			setup: func(m toolkitMocks, _ *runtime.State) {
				big := service.Artifact{Key: "github:artifact/7", Name: "report.zip", Size: 11, Fetch: func(context.Context, io.Writer) error {
					panic("fetched")
				}}
				m.source.On("WorkflowArtifact", mock.Anything, "report").Return(big, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report")
				return err
			},
			wantErr: workspace.ErrTooLarge,
			wantMsg: "workspace: over the size limit: artifact report.zip is 11 bytes, more than 10",
		},
		{
			name: "an artifact whose digest matches",
			setup: func(m toolkitMocks, _ *runtime.State) {
				a := report
				a.Digest = digest
				m.source.On("WorkflowArtifact", mock.Anything, "report").Return(a, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report")
				return err
			},
			check: hasFile(named("report"), at("1", "report.zip"), "zip"),
		},
		{
			name: "an artifact whose digest differs is not kept",
			setup: func(m toolkitMocks, _ *runtime.State) {
				a := report
				a.Digest = "sha256:" + hex.EncodeToString(make([]byte, 32))
				m.source.On("WorkflowArtifact", mock.Anything, "report").Return(a, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report")
				return err
			},
			wantErr: errDigest,
			check:   noFile("report"),
		},
		{
			name: "an artifact whose digest is not sha256",
			setup: func(m toolkitMocks, _ *runtime.State) {
				a := report
				a.Digest = "md5:abc"
				m.source.On("WorkflowArtifact", mock.Anything, "report").Return(a, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report")
				return err
			},
			wantErr: errDigest,
		},
		{
			name: "an artifact the engine cannot find",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.source.On("WorkflowArtifact", mock.Anything, "report").Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report")
				return err
			},
			wantErr: errBoom,
		},
		{
			name: "entries the artifact has",
			setup: func(m toolkitMocks, s *runtime.State) {
				reportArtifact(1)(m, s)
				m.archiver.On("ShouldContain", mock.Anything, fetched(s, "1", "report.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldContain(ctx, "report", entries)
			},
		},
		{
			name: "the entries the artifact has, exactly",
			setup: func(m toolkitMocks, s *runtime.State) {
				reportArtifact(1)(m, s)
				m.archiver.On("ShouldContainExactly", mock.Anything, fetched(s, "1", "report.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldContainExactly(ctx, "report", entries)
			},
		},
		{
			name: "entries the artifact must not have",
			setup: func(m toolkitMocks, s *runtime.State) {
				reportArtifact(1)(m, s)
				m.archiver.On("ShouldNotContain", mock.Anything, fetched(s, "1", "report.zip"), entries).Return(expect.ErrNotMet).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldNotContain(ctx, "report", entries)
			},
			wantErr: expect.ErrNotMet,
		},
		{
			name: "the artifact's checksum",
			setup: func(m toolkitMocks, s *runtime.State) {
				reportArtifact(1)(m, s)
				m.hasher.On("Verify", fetched(s, "1", "report.zip"), service.AlgorithmSHA256, "abc").Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldHaveChecksum(ctx, "report", service.AlgorithmSHA256, "abc")
			},
		},
		{
			name: "the artifact against a checksum file",
			setup: func(m toolkitMocks, s *runtime.State) {
				reportArtifact(1)(m, s)
				m.hasher.On("VerifyFile", fetched(s, "1", "report.zip"), scenarioFile(s, "sums", "abc  report.zip")).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldMatchChecksumFile(ctx, "report", service.FileRef{Alias: "sums"})
			},
		},
		{
			name: "a checksum file the scenario has not named",
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldMatchChecksumFile(ctx, "report", service.FileRef{Alias: "sums"})
			},
			wantErr: step.ErrNoFile,
		},
	})
}

func TestToolkitJobArtifacts(t *testing.T) {
	entries := []service.Entry{{SHA256: "abc"}}
	amd64 := artifact("gitlab:job/1/dist/app.zip", "app.zip", "amd64")
	arm64 := artifact("gitlab:job/2/dist/app.zip", "app.zip", "arm64")
	archive := artifact("gitlab:job/1", "artifacts.zip", "zip")
	one := func(m toolkitMocks, _ *runtime.State) {
		m.source.On("JobArtifact", mock.Anything, "build", "dist/app.zip").Return([]service.Artifact{amd64}, nil).Once()
	}
	matrix := func(m toolkitMocks, _ *runtime.State) {
		m.source.On("JobArtifact", mock.Anything, "build", "dist/app.zip").Return([]service.Artifact{amd64, arm64}, nil).Once()
	}
	whole := func(times int) func(m toolkitMocks, _ *runtime.State) {
		return func(m toolkitMocks, _ *runtime.State) {
			m.source.On("JobArtifacts", mock.Anything, "build").Return([]service.Artifact{archive}, nil).Times(times)
		}
	}
	run(t, []toolkitCase{
		{
			name:  "a job's artifact downloaded as its alias",
			setup: one,
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.JobArtifactIsDownloaded(ctx, "build", "dist/app.zip", "app")
				return err
			},
			check: hasFile(named("app"), at("1", "app.zip"), "amd64"),
		},
		{
			name: "a job's artifact downloaded again",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.source.On("JobArtifact", mock.Anything, "build", "dist/app.zip").Return([]service.Artifact{amd64}, nil).Twice()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.JobArtifactIsDownloaded(ctx, "build", "dist/app.zip", "app"); err != nil {
					return err
				}
				_, err := tk.JobArtifactIsDownloadedAgain(ctx, "build", "dist/app.zip", "app")
				return err
			},
			check: hasFile(named("app"), at("2", "app.zip"), "amd64"),
		},
		{
			name:  "a download needs one job, not a matrix",
			setup: matrix,
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.JobArtifactIsDownloaded(ctx, "build", "dist/app.zip", "app")
				return err
			},
			wantErr: errSeveralJobs,
			wantMsg: `builtin: a download or a checksum needs one job, not a matrix: job "build" names 2`,
		},
		{
			name: "an artifact the engine cannot find",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.source.On("JobArtifact", mock.Anything, "build", "dist/app.zip").Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldContain(ctx, "build", "dist/app.zip", entries)
			},
			wantErr: errBoom,
		},
		{
			name:  "a job's artifacts archive downloaded as its alias",
			setup: whole(1),
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.JobArtifactsAreDownloaded(ctx, "build", "artifacts")
				return err
			},
			check: hasFile(named("artifacts"), at("1", "artifacts.zip"), "zip"),
		},
		{
			name:  "a job's artifacts archive downloaded again",
			setup: whole(2),
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.JobArtifactsAreDownloaded(ctx, "build", "artifacts"); err != nil {
					return err
				}
				_, err := tk.JobArtifactsAreDownloadedAgain(ctx, "build", "artifacts")
				return err
			},
			check: hasFile(named("artifacts"), at("2", "artifacts.zip"), "zip"),
		},
		{
			name: "every matrix member's artifact is checked",
			setup: func(m toolkitMocks, s *runtime.State) {
				matrix(m, s)
				m.archiver.On("ShouldContain", mock.Anything, fetched(s, "1", "app.zip"), entries).Return(nil).Once()
				m.archiver.On("ShouldContain", mock.Anything, fetched(s, "2", "app.zip"), entries).Return(expect.ErrNotMet).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldContain(ctx, "build", "dist/app.zip", entries)
			},
			wantErr: expect.ErrNotMet,
			wantMsg: "gitlab:job/2/dist/app.zip: expectation not met",
		},
		{
			name: "a job's artifact, exactly",
			setup: func(m toolkitMocks, s *runtime.State) {
				one(m, s)
				m.archiver.On("ShouldContainExactly", mock.Anything, fetched(s, "1", "app.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldContainExactly(ctx, "build", "dist/app.zip", entries)
			},
		},
		{
			name: "entries a job's artifact must not have",
			setup: func(m toolkitMocks, s *runtime.State) {
				one(m, s)
				m.archiver.On("ShouldNotContain", mock.Anything, fetched(s, "1", "app.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldNotContain(ctx, "build", "dist/app.zip", entries)
			},
		},
		{
			name: "entries a job's artifacts archive has",
			setup: func(m toolkitMocks, s *runtime.State) {
				whole(1)(m, s)
				m.archiver.On("ShouldContain", mock.Anything, fetched(s, "1", "artifacts.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactsShouldContain(ctx, "build", entries)
			},
		},
		{
			name: "the entries a job's artifacts archive has, exactly",
			setup: func(m toolkitMocks, s *runtime.State) {
				whole(1)(m, s)
				m.archiver.On("ShouldContainExactly", mock.Anything, fetched(s, "1", "artifacts.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactsShouldContainExactly(ctx, "build", entries)
			},
		},
		{
			name: "entries a job's artifacts archive must not have",
			setup: func(m toolkitMocks, s *runtime.State) {
				whole(1)(m, s)
				m.archiver.On("ShouldNotContain", mock.Anything, fetched(s, "1", "artifacts.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactsShouldNotContain(ctx, "build", entries)
			},
		},
		{
			name: "a job's artifact's checksum",
			setup: func(m toolkitMocks, s *runtime.State) {
				one(m, s)
				m.hasher.On("Verify", fetched(s, "1", "app.zip"), service.AlgorithmSHA256, "abc").Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldHaveChecksum(ctx, "build", "dist/app.zip", service.AlgorithmSHA256, "abc")
			},
		},
		{
			name:  "a checksum needs one job, not a matrix",
			setup: matrix,
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldHaveChecksum(ctx, "build", "dist/app.zip", service.AlgorithmSHA256, "abc")
			},
			wantErr: errSeveralJobs,
		},
		{
			name: "a job's artifact against a checksum file",
			setup: func(m toolkitMocks, s *runtime.State) {
				one(m, s)
				m.hasher.On("VerifyFile", fetched(s, "1", "app.zip"), scenarioFile(s, "sums", "abc  app.zip")).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldMatchChecksumFile(ctx, "build", "dist/app.zip", service.FileRef{Alias: "sums"})
			},
		},
		{
			name: "a job's artifact against another of its artifacts",
			setup: func(m toolkitMocks, s *runtime.State) {
				one(m, s)
				sums := artifact("gitlab:job/1/dist/app.zip.sha256", "app.zip.sha256", "abc  app.zip")
				m.source.On("JobArtifact", mock.Anything, "build", "dist/app.zip.sha256").Return([]service.Artifact{sums}, nil).Once()
				m.hasher.On("VerifyFile", fetched(s, "1", "app.zip"), fetched(s, "2", "app.zip.sha256")).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldMatchChecksumArtifact(ctx, "build", "dist/app.zip", "dist/app.zip.sha256")
			},
		},
		{
			name: "a checksum artifact the engine cannot find",
			setup: func(m toolkitMocks, s *runtime.State) {
				one(m, s)
				m.source.On("JobArtifact", mock.Anything, "build", "dist/app.zip.sha256").Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldMatchChecksumArtifact(ctx, "build", "dist/app.zip", "dist/app.zip.sha256")
			},
			wantErr: errBoom,
		},
	})
}

func TestNewToolkitFactory(t *testing.T) {
	tests := []struct {
		name    string
		cfg     config.Configuration
		wantErr bool
	}{
		{
			name: "the tools of the configuration",
			cfg: config.Configuration{
				Archive: config.Archive{MaxEntries: 10},
				Registries: config.Registries{
					Maven:     config.Registry{PullWait: time.Minute},
					Npm:       config.NpmRegistry{Registry: config.Registry{PullWait: 2 * time.Minute}},
					Container: config.ContainerRegistry{Provider: config.ProviderPodman, PullWait: 3 * time.Minute},
				},
			},
		},
		{
			name:    "a platform that does not parse",
			cfg:     config.Configuration{Registries: config.Registries{Container: config.ContainerRegistry{Platform: "linux"}}},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := openState(t)
			source := &servicemock.MockBasedArtifactSource{}
			ws := workspace.New(s, workspace.Options{})

			// Act
			factory, err := newToolkitFactory(tt.cfg, config.BuildInfo{Name: "sauron"}, &http.Client{}, afero.NewMemMapFs(), zap.NewNop())

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			tk, ok := factory(ws, s, s, source).(*toolkit)
			require.True(t, ok)
			other, ok := factory(ws, s, s, source).(*toolkit)
			require.True(t, ok)
			assert.Same(t, ws, tk.ws)
			assert.Equal(t, source, tk.source)
			assert.NotNil(t, tk.downloader)
			assert.NotNil(t, tk.hasher)
			assert.NotNil(t, tk.archiver)
			assert.IsType(t, &maven.Resolver{}, tk.registries[service.EcosystemMaven].resolver)
			assert.Equal(t, time.Minute, tk.registries[service.EcosystemMaven].pullWait)
			assert.IsType(t, &npm.Registry{}, tk.registries[service.EcosystemNPM].resolver)
			assert.Equal(t, 2*time.Minute, tk.registries[service.EcosystemNPM].pullWait)
			assert.IsType(t, &image.Reader{}, tk.images)
			assert.Equal(t, 3*time.Minute, tk.imageWait)
			assert.IsType(t, &process.Runner{}, tk.runner)
			assert.Same(t, tk.runner, other.runner, "the tools are built once")
			assert.IsType(t, &container.Containers{}, tk.containers)
			assert.NotSame(t, tk.containers, other.containers, "each scenario has its containers")
		})
	}
}

func TestToolkitCleanup(t *testing.T) {
	errOther := errors.New("other")
	tests := []struct {
		name    string
		undos   []error
		wantErr []error
	}{
		{name: "nothing started"},
		{name: "every undo, the last pushed first", undos: []error{nil, nil}},
		{name: "a failed undo stops none of the others", undos: []error{errBoom, nil, errOther}, wantErr: []error{errBoom, errOther}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tk := &toolkit{}
			var ran []int
			for i, err := range tt.undos {
				tk.undo.Push(func(context.Context) error { ran = append(ran, i); return err })
			}

			// Act
			err := tk.Cleanup(t.Context())
			again := tk.Cleanup(t.Context())

			// Assert
			for _, want := range tt.wantErr {
				assert.ErrorIs(t, err, want)
			}
			if tt.wantErr == nil {
				require.NoError(t, err)
			}
			require.NoError(t, again, "each undo runs once")
			want := []int{}
			for i := range slices.Backward(tt.undos) {
				want = append(want, i)
			}
			assert.Equal(t, want, append([]int{}, ran...))
		})
	}
}

// The tests below drive the toolkit's archive sentences through the engine, with the
// formats newToolkitFactory wires and real archives built in memory.

type member struct {
	name string
	body string
	// link makes the member a link of the typeflag; its target is "target".
	link byte
}

func zipOf(t *testing.T, members ...member) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, m := range members {
		f, err := w.Create(m.name)
		require.NoError(t, err)
		_, err = f.Write([]byte(m.body))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return b.Bytes()
}

func tarOf(t *testing.T, members ...member) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, m := range members {
		h := &tar.Header{Name: m.name, Mode: 0o644, Typeflag: tar.TypeReg, Size: int64(len(m.body))}
		if m.link != 0 {
			h.Typeflag, h.Linkname, h.Size = m.link, "target", 0
		}
		require.NoError(t, w.WriteHeader(h))
		_, err := w.Write([]byte(m.body))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return b.Bytes()
}

func gzipOf(t *testing.T, content []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_, err := w.Write(content)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return b.Bytes()
}

// fixture is the archive testdata/name.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	return b
}

func rows(t *testing.T, globs ...string) []service.Entry {
	t.Helper()
	entries := make([]service.Entry, len(globs))
	for i, g := range globs {
		glob, err := step.ParseGlob(g)
		require.NoError(t, err)
		entries[i] = service.Entry{Glob: glob}
	}
	return entries
}

// sized is a row of the glob that has every match's content read, as a size is checked.
func sized(t *testing.T, glob string) []service.Entry {
	t.Helper()
	e := rows(t, glob)
	size := step.Size(1)
	e[0].Size = &size
	return e
}

// archiveToolkit is a toolkit from the factory, as the initializer builds it, with the
// archive written to the scenario's folder as file and named dist.
func archiveToolkit(t *testing.T, limits config.Archive, file string, content []byte) (*toolkit, *runtime.State) {
	t.Helper()
	s := openState(t)
	s.WithDir(t.TempDir())
	p := filepath.Join(s.Dir(), file)
	require.NoError(t, os.WriteFile(p, content, 0o600))
	require.NoError(t, s.SetFile("dist", p))
	factory, err := newToolkitFactory(config.Configuration{Archive: limits}, config.BuildInfo{Name: "sauron"}, &http.Client{}, afero.NewMemMapFs(), zap.NewNop())
	require.NoError(t, err)
	tk, ok := factory(workspace.New(s, workspace.Options{MaxAttempts: 1}), s, s, &servicemock.MockBasedArtifactSource{}).(*toolkit)
	require.True(t, ok)
	return tk, s
}

func TestToolkitArchiveFormats(t *testing.T) {
	files := []member{{name: "bin/app", body: "binary"}, {name: "META-INF/MANIFEST.MF", body: "Main-Class: App"}}
	tests := []struct {
		name    string
		file    string
		content []byte
		// entry and text are an entry of the archive and what it holds.
		entry, text string
		// globs are every file entry of the archive.
		globs []string
	}{
		{name: "zip", file: "app.zip", content: zipOf(t, files...), entry: "bin/app", text: "binary", globs: []string{"bin/app", "META-INF/*"}},
		{name: "jar", file: "app.jar", content: zipOf(t, files...), entry: "META-INF/MANIFEST.MF", text: "Main-Class", globs: []string{"bin/app", "META-INF/*"}},
		{name: "tar", file: "app.tar", content: tarOf(t, files...), entry: "bin/app", text: "binary", globs: []string{"bin/app", "META-INF/*"}},
		{name: "tar.gz", file: "app.tar.gz", content: gzipOf(t, tarOf(t, files...)), entry: "bin/app", text: "binary", globs: []string{"bin/app", "META-INF/*"}},
		{name: "tgz, detected by its bytes, not its extension", file: "app.tgz", content: gzipOf(t, tarOf(t, files...)), entry: "META-INF/MANIFEST.MF", text: "Main-Class", globs: []string{"bin/app", "META-INF/*"}},
		{name: "an executable jar, a zip behind a prefix", file: "app.jar", content: append([]byte("#!/bin/sh\nexec java -jar \"$0\"\n"), zipOf(t, files...)...), entry: "META-INF/MANIFEST.MF", text: "Main-Class", globs: []string{"bin/app", "META-INF/*"}},
		{name: "a plain gzip holds one entry named after the file", file: "notes.txt.gz", content: gzipOf(t, []byte("hello, world")), entry: "notes.txt", text: "hello", globs: []string{"notes.txt"}},
		// The fixtures are written by the CLIs at their defaults: zstd's window (2MiB, piped)
		// and xz's dictionary (8MiB) are over max_extracted_size, yet the content is small.
		{name: "tar.zst of zstd's default window", file: "app.tar.zst", content: fixture(t, "app.tar.zst"), entry: "bin/app", text: "binary", globs: []string{"bin/app", "META-INF/*"}},
		{name: "tar.xz of xz's default dictionary", file: "app.tar.xz", content: fixture(t, "app.tar.xz"), entry: "bin/app", text: "binary", globs: []string{"bin/app", "META-INF/*"}},
		{
			name: "tar.br whose first file is incompressible, detected by its name", file: "app.tar.br", content: fixture(t, "app.tar.br"),
			entry: "bin/app", text: "binary", globs: []string{"blob", "bin/app", "META-INF/*"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tk, s := archiveToolkit(t, config.Archive{MaxEntries: 10, MaxExtractedSize: 1 << 20}, tt.file, tt.content)
			ctx := t.Context()

			// Act
			errEntry := tk.ArchiveShouldContainEntry(ctx, "dist", tt.entry)
			errExactly := tk.ArchiveShouldContainExactly(ctx, "dist", rows(t, tt.globs...))
			errText := tk.ArchiveEntryShouldContain(ctx, "dist", tt.entry, tt.text)
			_, errExtract := tk.ArchiveEntryIsExtracted(ctx, "dist", tt.entry, "out")

			// Assert
			require.NoError(t, errEntry)
			require.NoError(t, errExactly)
			require.NoError(t, errText)
			require.NoError(t, errExtract)
			out, err := s.GetFile("out")
			require.NoError(t, err)
			data, err := os.ReadFile(out)
			require.NoError(t, err)
			assert.Contains(t, string(data), tt.text)
			assert.Equal(t, filepath.Base(tt.entry), filepath.Base(out))
		})
	}
}

func TestToolkitArchiveRefused(t *testing.T) {
	ok := member{name: "README.md", body: "hello"}
	tests := []struct {
		name    string
		limits  config.Archive
		file    string
		content []byte
		wantMsg string
	}{
		{
			name:    "a gzip that expands past archive.max_extracted_size",
			limits:  config.Archive{MaxExtractedSize: 1 << 10},
			file:    "bomb.gz",
			content: gzipOf(t, bytes.Repeat([]byte("a"), 1<<20)),
			wantMsg: "extracts to more than archive.max_extracted_size",
		},
		{
			name:    "a tar.gz that expands past archive.max_extracted_size",
			limits:  config.Archive{MaxExtractedSize: 1 << 10},
			file:    "bomb.tar.gz",
			content: gzipOf(t, tarOf(t, member{name: "zeros", body: string(make([]byte, 1<<20))})),
			wantMsg: "extracts to more than archive.max_extracted_size",
		},
		{
			name:    "a tar with a symbolic link",
			file:    "link.tar",
			content: tarOf(t, ok, member{name: "link", link: tar.TypeSymlink}),
			wantMsg: "is a symbolic link",
		},
		{
			name:    "a tar.gz with a hard link",
			file:    "link.tar.gz",
			content: gzipOf(t, tarOf(t, ok, member{name: "link", link: tar.TypeLink})),
			wantMsg: "unsafe entry",
		},
		{
			name:    "a tar that leaves its folder",
			file:    "evil.tar",
			content: tarOf(t, ok, member{name: "../evil", body: "x"}),
			wantMsg: "leaves its folder",
		},
		{
			name:    "a tar with more entries than archive.max_entries",
			limits:  config.Archive{MaxEntries: 1},
			file:    "many.tar",
			content: tarOf(t, ok, member{name: "other", body: "x"}),
			wantMsg: "more entries than archive.max_entries",
		},
		{
			name:    "a tar.gz's pax global headers count toward archive.max_entries",
			limits:  config.Archive{MaxEntries: 10},
			file:    "git.tar.gz",
			content: gzipOf(t, globalHeadersTar(t, 20)),
			wantMsg: "more entries than archive.max_entries",
		},
		{
			name:    "a file of no supported format names the formats tried",
			file:    "notes.txt",
			content: []byte("hello, world"),
			wantMsg: "not a supported archive (zip, tar, gz, zst, xz, bz2, lz4, sz, mz, br)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tk, _ := archiveToolkit(t, tt.limits, tt.file, tt.content)

			// Act
			err := tk.ArchiveShouldContain(t.Context(), "dist", sized(t, "*"))

			// Assert
			require.Error(t, err)
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

func TestToolkitArchiveEmptyTar(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		content []byte
	}{
		{name: "an empty tar", file: "empty.tar", content: tarOf(t)},
		{name: "an empty tar.gz is a tar, not one entry", file: "empty.tar.gz", content: gzipOf(t, tarOf(t))},
		{name: "a gzip of an all-zero block is an empty tar", file: "zero.gz", content: gzipOf(t, make([]byte, 512))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tk, _ := archiveToolkit(t, config.Archive{}, tt.file, tt.content)

			// Act
			err := tk.ArchiveShouldNotContain(t.Context(), "dist", rows(t, "*"))

			// Assert
			require.NoError(t, err)
		})
	}
}

// TestToolkitArchiveContext checks the step's ctx reaches the engine: a cancelled step
// stops before the archive's first entry.
func TestToolkitArchiveContext(t *testing.T) {
	tests := []struct {
		name string
		act  func(ctx context.Context, tk *toolkit) error
	}{
		{name: "an entry looked up by name", act: func(ctx context.Context, tk *toolkit) error {
			return tk.ArchiveShouldContainEntry(ctx, "dist", "README.md")
		}},
		{name: "an entry read", act: func(ctx context.Context, tk *toolkit) error {
			return tk.ArchiveEntryShouldContain(ctx, "dist", "README.md", "hello")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tk, _ := archiveToolkit(t, config.Archive{}, "app.tar.gz", gzipOf(t, tarOf(t, member{name: "README.md", body: "hello"})))
			ctx, cancel := context.WithCancel(t.Context())
			cancel()

			// Act
			err := tt.act(ctx, tk)

			// Assert
			require.ErrorIs(t, err, context.Canceled)
		})
	}
}

// globalHeadersTar is a tar of n pax global headers, then a README.md.
func globalHeadersTar(t *testing.T, n int) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for range n {
		require.NoError(t, w.WriteHeader(&tar.Header{
			Name: "pax_global_header", Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"comment": "x"},
		}))
	}
	require.NoError(t, w.WriteHeader(&tar.Header{Name: "README.md", Mode: 0o644, Typeflag: tar.TypeReg, Size: 5}))
	_, err := w.Write([]byte("hello"))
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return b.Bytes()
}

// TestToolkitArchiveUnreadBytes checks the limits hold over what a tar.gz inflates
// whether or not a sentence reads it: entry bodies no row reads, headers and padding.
func TestToolkitArchiveUnreadBytes(t *testing.T) {
	bomb := gzipOf(t, tarOf(t, member{name: "zeros", body: string(make([]byte, 1<<20))}, member{name: "README.md", body: "hello"}))
	tests := []struct {
		name    string
		limits  config.Archive
		content []byte
		act     func(t *testing.T, tk *toolkit) error
		wantMsg string
	}{
		{
			name: "an entry looked up by name", limits: config.Archive{MaxExtractedSize: 64 << 10}, content: bomb,
			act: func(t *testing.T, tk *toolkit) error {
				return tk.ArchiveShouldContainEntry(t.Context(), "dist", "README.md")
			},
			wantMsg: "extracts to more than archive.max_extracted_size",
		},
		{
			name: "rows of globs only", limits: config.Archive{MaxExtractedSize: 64 << 10}, content: bomb,
			act: func(t *testing.T, tk *toolkit) error {
				return tk.ArchiveShouldContain(t.Context(), "dist", rows(t, "*"))
			},
			wantMsg: "extracts to more than archive.max_extracted_size",
		},
		{
			name: "a sized row of another entry", limits: config.Archive{MaxExtractedSize: 64 << 10}, content: bomb,
			act: func(t *testing.T, tk *toolkit) error {
				return tk.ArchiveShouldNotContain(t.Context(), "dist", sized(t, "README.md"))
			},
			wantMsg: "extracts to more than archive.max_extracted_size",
		},
		{
			name: "another entry extracted", limits: config.Archive{MaxExtractedSize: 64 << 10}, content: bomb,
			act: func(t *testing.T, tk *toolkit) error {
				_, err := tk.ArchiveEntryIsExtracted(t.Context(), "dist", "README.md", "out")
				return err
			},
			wantMsg: "extracts to more than archive.max_extracted_size",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tk, _ := archiveToolkit(t, tt.limits, "bomb.tar.gz", tt.content)

			// Act
			err := tt.act(t, tk)

			// Assert
			require.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

// helloClass is the class file of `class Hello`, whose main prints "hello", written by
// hand so no JDK builds the tests: version 52 (Java 8), no constructor, no branch, so
// it needs no stack map.
func helloClass() []byte {
	var b bytes.Buffer
	u2 := func(v int) { b.WriteByte(byte(v >> 8)); b.WriteByte(byte(v)) }
	utf8 := func(s string) { b.WriteByte(1); u2(len(s)); b.WriteString(s) }
	ref := func(tag byte, refs ...int) {
		b.WriteByte(tag)
		for _, r := range refs {
			u2(r)
		}
	}
	const classTag, stringTag, fieldTag, methodTag, nameTypeTag = 7, 8, 9, 10, 12
	b.Write([]byte{0xca, 0xfe, 0xba, 0xbe})
	u2(0)
	u2(52)
	u2(22)
	ref(classTag, 2)                                        // #1
	utf8("Hello")                                           // #2
	ref(classTag, 4)                                        // #3
	utf8("java/lang/Object")                                // #4
	utf8("main")                                            // #5
	utf8("([Ljava/lang/String;)V")                          // #6
	utf8("Code")                                            // #7
	ref(fieldTag, 9, 11)                                    // #8 System.out
	ref(classTag, 10)                                       // #9
	utf8("java/lang/System")                                // #10
	ref(nameTypeTag, 12, 13)                                // #11
	utf8("out")                                             // #12
	utf8("Ljava/io/PrintStream;")                           // #13
	ref(stringTag, 15)                                      // #14
	utf8("hello")                                           // #15
	ref(methodTag, 17, 19)                                  // #16 PrintStream.println
	ref(classTag, 18)                                       // #17
	utf8("java/io/PrintStream")                             // #18
	ref(nameTypeTag, 20, 21)                                // #19
	utf8("println")                                         // #20
	utf8("(Ljava/lang/String;)V")                           // #21
	u2(0x0021)                                              // public super
	u2(1)                                                   // this
	u2(3)                                                   // super
	u2(0)                                                   // interfaces
	u2(0)                                                   // fields
	u2(1)                                                   // methods
	u2(0x0009)                                              // public static
	u2(5)                                                   // main
	u2(6)                                                   // ([Ljava/lang/String;)V
	u2(1)                                                   // attributes
	u2(7)                                                   // Code
	code := []byte{0xb2, 0, 8, 0x12, 14, 0xb6, 0, 16, 0xb1} // getstatic #8, ldc #14, invokevirtual #16, return
	u2(0)                                                   // attribute length, a u4
	u2(2 + 2 + 4 + len(code) + 2 + 2)                       //
	u2(2)                                                   // max stack
	u2(1)                                                   // max locals
	u2(0)                                                   // code length, a u4
	u2(len(code))                                           //
	b.Write(code)
	u2(0) // exception table
	u2(0) // code attributes
	u2(0) // class attributes
	return b.Bytes()
}

// mavenRepository serves the jar org.example:hello:1.0.0 and its .sha256, and nothing else.
func mavenRepository(t *testing.T, jar []byte) *httptest.Server {
	t.Helper()
	const path = "/org/example/hello/1.0.0/hello-1.0.0.jar"
	sum := sha256.Sum256(jar)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(jar) })
	mux.HandleFunc("GET "+path+".sha256", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, hex.EncodeToString(sum[:])+"  hello-1.0.0.jar\n")
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// javaRuns reports whether a java on PATH runs, as macOS's stub does not without a JDK.
func javaRuns(t *testing.T, cfg config.Commands) bool {
	t.Helper()
	res, err := process.New(cfg, "SAURON").Run(t.Context(), service.Command{Path: "java", Args: []string{"-version"}})
	return err == nil && res.ExitCode == 0
}

func TestToolkitEndToEnd(t *testing.T) {
	jar := zipOf(t, member{name: "META-INF/MANIFEST.MF", body: "Manifest-Version: 1.0\r\nMain-Class: Hello\r\n\r\n"}, member{name: "Hello.class", body: string(helloClass())})
	tests := []struct {
		name  string
		java  bool
		setup func(s *runtime.State)
		act   func(ctx context.Context, tk Toolkit) error
	}{
		{
			name: "a jar of a Maven repository, fetched and run with java",
			java: true,
			act: func(ctx context.Context, tk Toolkit) error {
				const hello = "org.example:hello:1.0.0"
				return errors.Join(
					tk.PackageShouldExist(ctx, service.EcosystemMaven, hello),
					tk.PackageShouldNotExist(ctx, service.EcosystemMaven, "org.example:hello:2.0.0"),
					second(tk.PackageIsDownloaded(ctx, service.EcosystemMaven, hello, "hello")),
					tk.ArchiveShouldContainEntry(ctx, "hello", "Hello.class"),
					second(tk.JarIsRun(ctx, "hello", nil)),
					tk.ExitCodeShouldBe(ctx, 0),
					tk.OutputShouldContain(ctx, "hello"),
				)
			},
		},
		{
			name: "a script run in a new folder, its exit code and outputs kept",
			setup: func(s *runtime.State) {
				scenarioFile(s, "cli", "#!/bin/sh\n[ -z \"$(ls -A)\" ] && echo \"empty $1\"\necho oops >&2\nexit 3\n")
			},
			act: func(ctx context.Context, tk Toolkit) error {
				return errors.Join(
					second(tk.FileIsRun(ctx, "cli", []string{"folder"})),
					tk.ExitCodeShouldBe(ctx, 3),
					tk.OutputShouldContain(ctx, "empty folder"),
					tk.ErrorOutputShouldContain(ctx, "oops"),
				)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := mavenRepository(t, jar)
			cfg := config.Configuration{
				HTTP:       config.HTTP{Servers: map[string]config.Server{"repo": {URL: srv.URL, Security: config.Security{Type: config.SecurityBearer, Token: "t"}}}},
				Registries: config.Registries{Maven: config.Registry{Server: "repo"}, Container: config.ContainerRegistry{Provider: config.ProviderDocker}},
				Execution:  config.Execution{Commands: config.Commands{MaxOutput: 1 << 20}},
			}
			if tt.java && !javaRuns(t, cfg.Execution.Commands) {
				t.Skip("no java runs on this host")
			}
			factory, err := newToolkitFactory(cfg, config.BuildInfo{Name: "sauron"}, srv.Client(), afero.NewMemMapFs(), zap.NewNop())
			require.NoError(t, err)
			s := openState(t)
			s.WithDir(t.TempDir())
			if tt.setup != nil {
				tt.setup(s)
			}
			tk := factory(workspace.New(s, workspace.Options{MaxAttempts: 1}), s, s, &servicemock.MockBasedArtifactSource{})

			// Act
			err = tt.act(t.Context(), tk)

			// Assert
			require.NoError(t, err)
			require.NoError(t, tk.Cleanup(t.Context()))
		})
	}
}

// second is the error of a sentence that also returns its ctx.
func second(_ context.Context, err error) error {
	return err
}
