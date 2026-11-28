// Package integration runs the built sauron binary as a user would. SAURON_BINARY
// names it; by default ../cli/bin/sauron, which `make cli/build` produces.
package integration

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The fixtures: a collection is a folder holding many feature files, under testdata/collection/<name>;
// a singleton is one feature file on its own, under testdata/singleton.
const (
	collectionSmoke = "testdata/collection/smoke"
	singletonBroken = "testdata/singleton/broken.feature"
	// singletonDownload downloads {{ .Parameters.base }}/app.zip and checks it.
	singletonDownload = "testdata/singleton/download.feature"
	// unreachable is a configuration whose repository is a local port nothing listens on.
	unreachable = "testdata/sauron.yaml"
)

func binary(t *testing.T) string {
	t.Helper()
	path := os.Getenv("SAURON_BINARY")
	if path == "" {
		path = filepath.Join("..", "cli", "bin", "sauron")
	}
	abs, err := filepath.Abs(path)
	require.NoError(t, err)
	_, err = os.Stat(abs)
	require.NoError(t, err, "no sauron binary at %s: run `make cli/build` or set SAURON_BINARY", abs)
	return abs
}

func sauron(t *testing.T, args ...string) (string, error) {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), binary(t), args...).CombinedOutput()
	return string(out), err
}

func TestVersion(t *testing.T) {
	out, err := sauron(t, "version")
	require.NoError(t, err, out)
	assert.Regexp(t, `^\S+ \S+ \(\S+\)\n$`, out)
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    []string
		wantErr bool
	}{
		{
			name: "a collection: each of its feature files",
			args: []string{"validate", collectionSmoke},
			want: []string{"ok       " + collectionSmoke + "/merge_request.feature", "ok       " + collectionSmoke + "/release.feature"},
		},
		{
			name: "one feature of a collection given directly",
			args: []string{"validate", collectionSmoke + "/release.feature"},
			want: []string{"ok       " + collectionSmoke + "/release.feature (1 scenarios)"},
		},
		{
			name:    "singleton feature with a syntax error",
			args:    []string{"validate", singletonBroken},
			want:    []string{"invalid  " + singletonBroken},
			wantErr: true,
		},
		{
			name:    "one path only",
			args:    []string{"validate", collectionSmoke, singletonBroken},
			want:    []string{"accepts 1 arg(s), received 2"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := sauron(t, tt.args...)
			if tt.wantErr {
				require.Error(t, err, out)
			} else {
				require.NoError(t, err, out)
			}
			for _, w := range tt.want {
				assert.Contains(t, out, w)
			}
		})
	}
}

func TestRunWritesReport(t *testing.T) {
	// Arrange
	report := filepath.Join(t.TempDir(), "report")
	scenarios := []string{
		filepath.Join(report, "smoke", "merge_request", "Deploy-waits-for-a-manual-trigger"),
		filepath.Join(report, "smoke", "release", "Release-publishes-the-version-from-the-commit"),
	}

	// Act
	out, err := sauron(t, "run", "--config", unreachable, "--parameter", "unused_secret=p4ram-value", collectionSmoke, report)

	// Assert
	// The repository is unreachable, so every scenario fails.
	require.Error(t, err, out)
	assert.Contains(t, out, "Report: "+report)
	run := readFile(t, filepath.Join(report, "overview.yaml"))
	assert.Regexp(t, `(?m)^kind: RunReport$`, run)
	assert.Regexp(t, `(?m)^status: finished$`, run)
	assert.Regexp(t, `(?m)^verdict: failed$`, run)
	for _, dir := range scenarios {
		assert.Regexp(t, `(?m)^outcome: failed$`, readFile(t, filepath.Join(dir, "overview.yaml")))
		assert.FileExists(t, filepath.Join(dir, "bdd.txt"))
	}
	bdd := readFile(t, filepath.Join(scenarios[0], "bdd.txt"))
	assert.Contains(t, bdd, "Scenario: Deploy waits for a manual trigger")
	assert.Contains(t, bdd, `  And the branch "develop"`, "a step's keyword as written")
	require.NoError(t, filepath.WalkDir(report, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content := readFile(t, path)
		assert.NotContains(t, content, "unused_secret", "no parameter in %s", path)
		assert.NotContains(t, content, "p4ram-value", "no parameter in %s", path)
		return nil
	}))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

// release is a zip archive holding bin/app and VERSION.
func release(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range map[string]string{"bin/app": "#!/bin/sh\n", "VERSION": "1.4.0\n"} {
		f, err := w.Create(name)
		require.NoError(t, err)
		_, err = f.Write([]byte(body))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return buf.Bytes()
}

// row matches the table row of the scenario of feature at line, with its status. The output
// holds the progress rows of stderr and the final table of stdout: either matches.
func row(feature string, line int, status string) string {
	return fmt.Sprintf(`%s:%d +<none> +%s +\d+/\d+ +\S+`, regexp.QuoteMeta(feature), line, status)
}

func TestRunDownloadsAndChecksAFile(t *testing.T) {
	tests := []struct {
		name    string
		sums    func(archive []byte) string
		want    []string
		wantErr bool
	}{
		{
			name: "the archive matches its checksum file",
			sums: func(archive []byte) string {
				sum := sha256.Sum256(archive)
				return hex.EncodeToString(sum[:]) + "  app.zip\n"
			},
			want: []string{row(singletonDownload, 3, "Passed"), `1/1 scenarios {3}1 passed`},
		},
		{
			name:    "the archive does not match its checksum file",
			sums:    func([]byte) string { return hex.EncodeToString(make([]byte, sha256.Size)) + "  app.zip\n" },
			want:    []string{row(singletonDownload, 3, "Failed"), `Failures:`, "app.zip has the sha256 checksum", `1/1 scenarios {3}1 failed`},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			archive := release(t)
			var downloads atomic.Int32
			mux := http.NewServeMux()
			mux.HandleFunc("GET /app.zip", func(w http.ResponseWriter, _ *http.Request) {
				downloads.Add(1)
				_, _ = w.Write(archive)
			})
			mux.HandleFunc("GET /SHA256SUMS", func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(tt.sums(archive)))
			})
			srv := httptest.NewServer(mux)
			t.Cleanup(srv.Close)

			// Act
			out, err := sauron(t, "run", "--config", unreachable, "--parameter", "base="+srv.URL, singletonDownload, t.TempDir())

			// Assert
			if tt.wantErr {
				require.Error(t, err, out)
			} else {
				require.NoError(t, err, out)
			}
			for _, w := range tt.want {
				assert.Regexp(t, w, out)
			}
			assert.Equal(t, int32(1), downloads.Load(), "a URL is downloaded once per scenario")
		})
	}
}
