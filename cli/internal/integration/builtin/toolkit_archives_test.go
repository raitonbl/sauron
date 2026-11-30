package builtin

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration/builtin/process"
	"github.com/raitonbl/sauron/cli/internal/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/expect"
	servicemock "github.com/raitonbl/sauron/cli/internal/integration/service/mock"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
	"github.com/raitonbl/sauron/plugin-sdk/step"
)

func TestToolkitArchive(t *testing.T) {
	entries := []service.Entry{{SHA256: "abc"}}
	readme := func(content string) func(m toolkitMocks, s *runtime.State) {
		return func(m toolkitMocks, s *runtime.State) {
			m.archiver.On("Read", mock.Anything, scenarioFile(s, "dist", "zip"), "README.md", mock.Anything).Return(content, nil).Once()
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
				m.archiver.On("Read", mock.Anything, scenarioFile(s, "dist", "zip"), "README.md", mock.Anything).Return("", errBoom).Once()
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
			name:     "an entry of archive.max_saved_entry_size is saved",
			maxSaved: 5,
			setup:    readme("1.4.0"),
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
			name:     "an entry over archive.max_saved_entry_size is not saved",
			maxSaved: 5,
			setup:    readme("1.4.10"),
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ArchiveEntryIsSaved(ctx, "dist", "README.md", "version")
				return err
			},
			wantMsg: "builtin: archive dist entry README.md: more than archive.max_saved_entry_size (5 bytes)",
			check: func(t *testing.T, s *runtime.State) {
				var got string
				assert.Error(t, s.Get("version", &got))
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

// The tests below drive the toolkit's archive sentences through the engine, with the
// formats newToolkitFactory wires and real archives built in memory.

func tarOf(t *testing.T, members ...member) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, m := range members {
		require.NoError(t, w.WriteHeader(&tar.Header{Name: m.name, Mode: 0o644, Typeflag: tar.TypeReg, Size: int64(len(m.body))}))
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
	s := archiveState(t, file, content)
	return scenarioToolkit(t, archiveFactory(t, limits), s), s
}

func archiveState(t *testing.T, file string, content []byte) *runtime.State {
	t.Helper()
	s := openState(t)
	s.WithDir(t.TempDir())
	p := filepath.Join(s.Dir(), file)
	require.NoError(t, os.WriteFile(p, content, 0o600))
	require.NoError(t, s.SetFile("dist", p))
	return s
}

func archiveFactory(t *testing.T, limits config.Archive) ToolkitFactory {
	t.Helper()
	factory, err := newToolkitFactory(config.Configuration{Archive: limits}, config.BuildInfo{Name: "sauron"}, &http.Client{}, new(process.Groups), zap.NewNop())
	require.NoError(t, err)
	return factory
}

func scenarioToolkit(t *testing.T, factory ToolkitFactory, s *runtime.State) *toolkit {
	t.Helper()
	tk, ok := factory(workspace.New(s, workspace.Options{MaxAttempts: 1}), s, s, &servicemock.MockBasedArtifactSource{}).(*toolkit)
	require.True(t, ok)
	return tk
}

func TestToolkitArchiveFormats(t *testing.T) {
	files := []member{{name: "bin/app", body: "binary"}, {name: "META-INF/MANIFEST.MF", body: "Main-Class: App"}}
	tests := []struct {
		name        string
		file        string
		content     []byte
		entry, text string
		globs       []string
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
			name:    "a tar with more entries than archive.max_entries",
			limits:  config.Archive{MaxEntries: 1},
			file:    "many.tar",
			content: tarOf(t, ok, member{name: "other", body: "x"}),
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

// TestToolkitArchiveChecks checks an archive's check is reused within its scenario, keyed
// by path, size and mtime: the file is rewritten unsafe, at the same size, between steps.
func TestToolkitArchiveChecks(t *testing.T) {
	sameMtime := func(t *testing.T, path string, mtime time.Time) {
		require.NoError(t, os.Chtimes(path, mtime, mtime))
	}
	laterMtime := func(t *testing.T, path string, mtime time.Time) {
		require.NoError(t, os.Chtimes(path, mtime, mtime.Add(time.Hour)))
	}
	tests := []struct {
		name string
		// mtime sets the rewritten file's mtime from the one it had.
		mtime func(t *testing.T, path string, mtime time.Time)
		// pick is the scenario that runs the second step.
		pick    func(first, second *toolkit) *toolkit
		wantMsg string
	}{
		{name: "its scenario reuses the check while size and mtime hold", mtime: sameMtime, pick: func(first, _ *toolkit) *toolkit { return first }},
		{name: "its scenario checks a file of another mtime again", mtime: laterMtime, pick: func(first, _ *toolkit) *toolkit { return first }, wantMsg: "unsafe entry"},
		{name: "another scenario makes its own check", mtime: sameMtime, pick: func(_, second *toolkit) *toolkit { return second }, wantMsg: "unsafe entry"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := archiveState(t, "app.tar", tarOf(t, member{name: "ab/evil", body: "x"}))
			factory := archiveFactory(t, config.Archive{})
			first, second := scenarioToolkit(t, factory, s), scenarioToolkit(t, factory, s)
			path, err := s.GetFile("dist")
			require.NoError(t, err)
			require.NoError(t, first.ArchiveShouldContainEntry(t.Context(), "dist", "ab/evil"))
			info, err := os.Stat(path)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(path, tarOf(t, member{name: "../evil", body: "x"}), 0o600))
			tt.mtime(t, path, info.ModTime())

			// Act
			err = tt.pick(first, second).ArchiveShouldContainEntry(t.Context(), "dist", "ab/evil")

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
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
