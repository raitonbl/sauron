package builtin

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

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
	factory, err := newToolkitFactory(config.Configuration{Archive: limits}, &http.Client{}, afero.NewMemMapFs())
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
		{name: "a plain gzip holds one entry named after the file", file: "notes.txt.gz", content: gzipOf(t, []byte("hello, world")), entry: "notes.txt", text: "hello", globs: []string{"notes.txt"}},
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
			content: gzipOf(t, make([]byte, 1<<20)),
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
			name:    "a file of no supported format names the formats tried",
			file:    "notes.txt",
			content: []byte("hello, world"),
			wantMsg: "not a supported archive (zip, gzip, tar)",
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
		{
			name: "global headers count toward max_entries", limits: config.Archive{MaxEntries: 2}, content: gzipOf(t, globalHeadersTar(t, 3)),
			act: func(t *testing.T, tk *toolkit) error {
				return tk.ArchiveShouldContainEntry(t.Context(), "dist", "README.md")
			},
			wantMsg: "more entries than archive.max_entries",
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
