package git

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// What Browse asks of git: a clone, a fetch, the file list and each index's bytes. A full clone against one without
// blobs that fetches the index files together; clone-bytes is the clone's size on disk.
func BenchmarkClientBrowse(b *testing.B) {
	uri := newBrowseRemote(b)
	for _, bc := range []struct {
		name       string
		opts       []CloneOption
		fetchBlobs bool
	}{
		{name: "full"},
		{name: "blob:none+batch", opts: []CloneOption{WithoutBlobs()}, fetchBlobs: true},
	} {
		b.Run(bc.name, func(b *testing.B) {
			c := New()
			dir := filepath.Join(b.TempDir(), "clone")
			var size int64
			for b.Loop() {
				require.NoError(b, c.Clone(b.Context(), uri, dir, bc.opts...))
				commit, err := c.Fetch(b.Context(), dir, "main")
				require.NoError(b, err)
				files, err := c.ListFiles(b.Context(), dir, commit)
				require.NoError(b, err)
				indexes := slices.DeleteFunc(files, func(f string) bool { return path.Base(f) != "index.yaml" })
				require.Len(b, indexes, 20)
				if bc.fetchBlobs {
					require.NoError(b, c.FetchBlobs(b.Context(), dir, commit, indexes))
				}
				for _, index := range indexes {
					_, err := c.Show(b.Context(), dir, commit, index)
					require.NoError(b, err)
				}
				size = dirSize(b, dir)
				require.NoError(b, os.RemoveAll(dir))
			}
			b.ReportMetric(float64(size), "clone-bytes")
		})
	}
}

// A file:// bare repository that filters: 500 feature files in 25 folders, 20 of them with an index, and 300 commits
// that each rewrite ten feature files.
func newBrowseRemote(b *testing.B) string {
	b.Helper()
	root := b.TempDir()
	work := filepath.Join(root, "work")
	bare := filepath.Join(root, "remote.git")
	gitIn(b, "", "init", "-q", "-b", "main", work)
	// The maintenance git starts in the background after a commit would race the next commit and the bare clone.
	gitIn(b, work, "config", "maintenance.auto", "false")
	feature := func(n, rev int) string {
		return filepath.Join(work, fmt.Sprintf("f%02d", n%25), fmt.Sprintf("s%03d.feature", n))
	}
	body := func(n, rev int) string {
		return fmt.Sprintf("Feature: %d revision %d\n", n, rev) + strings.Repeat("  Scenario: a step that does something\n", 50)
	}
	for n := range 500 {
		writeFile(b, feature(n, 0), body(n, 0))
	}
	for folder := range 20 {
		writeFile(b, filepath.Join(work, fmt.Sprintf("f%02d", folder), "index.yaml"), fmt.Sprintf("name: folder %d\n", folder))
	}
	gitIn(b, work, "add", ".")
	gitIn(b, work, "commit", "-q", "-m", "0")
	for rev := 1; rev < 300; rev++ {
		for i := range 10 {
			n := (rev*10 + i) % 500
			writeFile(b, feature(n, rev), body(n, rev))
		}
		gitIn(b, work, "commit", "-q", "-am", fmt.Sprint(rev))
	}
	gitIn(b, "", "clone", "-q", "--bare", work, bare)
	gitIn(b, bare, "config", "uploadpack.allowFilter", "true")
	return "file://" + filepath.ToSlash(bare)
}

func dirSize(b *testing.B, dir string) int64 {
	b.Helper()
	var size int64
	require.NoError(b, filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		size += info.Size()
		return err
	}))
	return size
}
