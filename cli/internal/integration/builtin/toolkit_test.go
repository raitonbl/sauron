package builtin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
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
}

// toolkitCase is a case of the toolkit's tests: setup sets the mocks' expectations and
// the scenario's files, act calls the toolkit, check looks at the State afterwards.
type toolkitCase struct {
	name    string
	maxSize int64
	setup   func(m toolkitMocks, s *runtime.State)
	act     func(ctx context.Context, tk *toolkit) error
	wantErr error
	wantMsg string
	check   func(t *testing.T, s *runtime.State)
}

// run runs each case on a toolkit of mocks and a scenario's open State, in a folder of
// its own.
func run(t *testing.T, tests []toolkitCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := openState(t)
			s.WithDir(t.TempDir())
			m := toolkitMocks{&MockBasedDownloader{}, &MockBasedHasher{}, &MockBasedArchiver{}, &servicemock.MockBasedArtifactSource{}}
			if tt.setup != nil {
				tt.setup(m, s)
			}
			tk := &toolkit{
				downloader: m.downloader, hasher: m.hasher, archiver: m.archiver, maxSize: tt.maxSize,
				ws: workspace.New(s, workspace.Options{MaxAttempts: 1}), files: s, values: s, source: m.source,
			}

			// Act
			err := tt.act(t.Context(), tk)

			// Assert
			mock.AssertExpectationsForObjects(t, m.downloader, m.hasher, m.archiver, m.source)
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
		})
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
			m.archiver.On("Read", scenarioFile(s, "dist", "zip"), "README.md").Return([]byte(content), nil).Once()
		}
	}
	run(t, []toolkitCase{
		{
			name: "an entry the archive has",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.archiver.On("ShouldContainEntry", scenarioFile(s, "dist", "zip"), "bin/app").Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error { return tk.ArchiveShouldContainEntry(ctx, "dist", "bin/app") },
		},
		{
			name: "an entry the archive must not have",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.archiver.On("ShouldNotContainEntry", scenarioFile(s, "dist", "zip"), "bin/app").Return(expect.ErrNotMet).Once()
			},
			act:     func(ctx context.Context, tk *toolkit) error { return tk.ArchiveShouldNotContainEntry(ctx, "dist", "bin/app") },
			wantErr: expect.ErrNotMet,
		},
		{
			name: "entries the archive has",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.archiver.On("ShouldContain", scenarioFile(s, "dist", "zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error { return tk.ArchiveShouldContain(ctx, "dist", entries) },
		},
		{
			name: "the entries the archive has, exactly",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.archiver.On("ShouldContainExactly", scenarioFile(s, "dist", "zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error { return tk.ArchiveShouldContainExactly(ctx, "dist", entries) },
		},
		{
			name: "entries the archive must not have",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.archiver.On("ShouldNotContain", scenarioFile(s, "dist", "zip"), entries).Return(nil).Once()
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
			act:   func(ctx context.Context, tk *toolkit) error { return tk.ArchiveEntryShouldContain(ctx, "dist", "README.md", "Sauron") },
		},
		{
			name:    "an entry that does not contain the text",
			setup:   readme("# Hecate"),
			act:     func(ctx context.Context, tk *toolkit) error { return tk.ArchiveEntryShouldContain(ctx, "dist", "README.md", "Sauron") },
			wantErr: expect.ErrNotMet,
			wantMsg: `expectation not met: archive dist entry README.md does not contain "Sauron"`,
		},
		{
			name:  "an entry without the text",
			setup: readme("# Hecate"),
			act:   func(ctx context.Context, tk *toolkit) error { return tk.ArchiveEntryShouldNotContain(ctx, "dist", "README.md", "Sauron") },
		},
		{
			name:    "an entry that contains the text it must not",
			setup:   readme("# Sauron"),
			act:     func(ctx context.Context, tk *toolkit) error { return tk.ArchiveEntryShouldNotContain(ctx, "dist", "README.md", "Sauron") },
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
				m.archiver.On("Read", scenarioFile(s, "dist", "zip"), "README.md").Return(nil, errBoom).Once()
			},
			act:     func(ctx context.Context, tk *toolkit) error { return tk.ArchiveEntryShouldContain(ctx, "dist", "README.md", "x") },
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
				m.archiver.On("Extract", scenarioFile(s, "dist", "zip"), "config/app.yaml", mock.Anything).Run(writes("replicas: 2", 2)).Return(nil).Once()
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
				m.archiver.On("Extract", scenarioFile(s, "dist", "zip"), "app.yaml", mock.Anything).Return(errBoom).Once()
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
				m.archiver.On("ShouldContain", fetched(s, "1", "app.zip"), entries).Return(nil).Once()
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
				m.archiver.On("ShouldContainExactly", fetched(s, "1", "app.zip"), entries).Return(nil).Once()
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
				m.archiver.On("ShouldContain", fetched(s, "1", "report.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error { return tk.WorkflowArtifactShouldContain(ctx, "report", entries) },
		},
		{
			name: "the entries the artifact has, exactly",
			setup: func(m toolkitMocks, s *runtime.State) {
				reportArtifact(1)(m, s)
				m.archiver.On("ShouldContainExactly", fetched(s, "1", "report.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldContainExactly(ctx, "report", entries)
			},
		},
		{
			name: "entries the artifact must not have",
			setup: func(m toolkitMocks, s *runtime.State) {
				reportArtifact(1)(m, s)
				m.archiver.On("ShouldNotContain", fetched(s, "1", "report.zip"), entries).Return(expect.ErrNotMet).Once()
			},
			act:     func(ctx context.Context, tk *toolkit) error { return tk.WorkflowArtifactShouldNotContain(ctx, "report", entries) },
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
				m.archiver.On("ShouldContain", fetched(s, "1", "app.zip"), entries).Return(nil).Once()
				m.archiver.On("ShouldContain", fetched(s, "2", "app.zip"), entries).Return(expect.ErrNotMet).Once()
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
				m.archiver.On("ShouldContainExactly", fetched(s, "1", "app.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldContainExactly(ctx, "build", "dist/app.zip", entries)
			},
		},
		{
			name: "entries a job's artifact must not have",
			setup: func(m toolkitMocks, s *runtime.State) {
				one(m, s)
				m.archiver.On("ShouldNotContain", fetched(s, "1", "app.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldNotContain(ctx, "build", "dist/app.zip", entries)
			},
		},
		{
			name: "entries a job's artifacts archive has",
			setup: func(m toolkitMocks, s *runtime.State) {
				whole(1)(m, s)
				m.archiver.On("ShouldContain", fetched(s, "1", "artifacts.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error { return tk.JobArtifactsShouldContain(ctx, "build", entries) },
		},
		{
			name: "the entries a job's artifacts archive has, exactly",
			setup: func(m toolkitMocks, s *runtime.State) {
				whole(1)(m, s)
				m.archiver.On("ShouldContainExactly", fetched(s, "1", "artifacts.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactsShouldContainExactly(ctx, "build", entries)
			},
		},
		{
			name: "entries a job's artifacts archive must not have",
			setup: func(m toolkitMocks, s *runtime.State) {
				whole(1)(m, s)
				m.archiver.On("ShouldNotContain", fetched(s, "1", "artifacts.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error { return tk.JobArtifactsShouldNotContain(ctx, "build", entries) },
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
		name string
		cfg  config.Configuration
	}{
		{name: "the tools of the configuration", cfg: config.Configuration{Archive: config.Archive{MaxEntries: 10}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := openState(t)
			source := &servicemock.MockBasedArtifactSource{}
			ws := workspace.New(s, workspace.Options{})

			// Act
			factory, err := newToolkitFactory(tt.cfg, &http.Client{}, afero.NewMemMapFs())

			// Assert
			require.NoError(t, err)
			tk, ok := factory(ws, s, s, source).(*toolkit)
			require.True(t, ok)
			assert.Same(t, ws, tk.ws)
			assert.Equal(t, source, tk.source)
			assert.NotNil(t, tk.downloader)
			assert.NotNil(t, tk.hasher)
			assert.NotNil(t, tk.archiver)
		})
	}
}
