// Package integration runs the built sauron binary as a user would. SAURON_BINARY
// names it; by default ../cli/bin/sauron, which `make cli/build` produces.
package integration

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The fixtures: a project is a folder holding many feature files, under testdata/project/<name>;
// a singleton is one feature file on its own, under testdata/singleton.
const (
	projectSmoke = "testdata/project/smoke"
	// a.feature and sub.feature at its root, sub/a.feature one folder down; a broken file two folders down and one
	// in a hidden folder, which a run never reads.
	projectFolders = "testdata/project/folders"
	// bad.preset.yaml sets a value the index's type refuses, which deploy.feature reads; unknown.feature names no preset.
	projectPresets  = "testdata/project/presets"
	singletonBroken = "testdata/singleton/broken.feature"
	// Downloads {{ .Parameters.base }}/app.zip and checks it.
	singletonDownload = "testdata/singleton/download.feature"
	// Holds a step no sentence matches.
	singletonUndefined = "testdata/singleton/undefined.feature"
	// A configuration whose repository is a local port nothing listens on.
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

// Runs sauron with a SAURON_HOME of its own, so no test reads or writes the user's home.
func sauron(t *testing.T, args ...string) (string, error) {
	t.Helper()
	return sauronIn(t, t.TempDir(), args...)
}

func sauronIn(t *testing.T, home string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), binary(t), args...)
	cmd.Env = append(os.Environ(), "SAURON_HOME="+home)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestVersion(t *testing.T) {
	out, err := sauron(t, "version", "--server", "http://127.0.0.1:"+freePort(t))
	require.NoError(t, err, out)
	assert.Regexp(t, `^Client:  \S+ \(\S+\)\nServer:  <none>  cannot reach http://127\.0\.0\.1:\d+\n$`, out)
}

// Starts sauron serve on a free port with home as its home, and returns its address and how to stop it: a signal,
// then its exit status.
func serve(t *testing.T, home string) (string, func() (int, string)) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), binary(t), "serve", "--config", unreachable, "--port", freePort(t), "--no-browser")
	cmd.Env = append(os.Environ(), "SAURON_HOME="+home)
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	lines := bufio.NewScanner(stdout)
	require.True(t, lines.Scan(), "serve printed no address; stderr: %s", errOut.String())
	return lines.Text(), func() (int, string) {
		require.NoError(t, cmd.Process.Signal(os.Interrupt))
		return exitCode(cmd.Wait()), errOut.String()
	}
}

// sauron serve answers the other commands on its port, and a signal ends it with 130.
func TestServeAnswersVersion(t *testing.T) {
	// Arrange
	home := t.TempDir()
	server, stop := serve(t, home)

	// Act
	out, versionErr := sauronIn(t, home, "version", "--server", server)
	status, errOut := stop()

	// Assert
	assert.Regexp(t, `^http://127\.0\.0\.1:\d+/$`, server)
	require.NoError(t, versionErr, out)
	assert.Regexp(t, `\nServer:  \S+ \(\S+\)  http://127\.0\.0\.1:\d+\n$`, out)
	assert.Equal(t, 130, status, errOut)
}

// get, describe and config view read what the web API answers.
func TestServeAnswersTheReads(t *testing.T) {
	// Arrange
	home := t.TempDir()
	require.NoError(t, os.CopyFS(filepath.Join(home, "projects", "smoke"), os.DirFS(projectSmoke)))
	server, stop := serve(t, home)
	t.Cleanup(func() { stop() })
	resp, err := http.Post(server+"api/v1/execution", "application/json", strings.NewReader(`{"name":"first","project":"smoke","maximumConcurrency":2}`))
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	tests := []struct {
		name     string
		args     []string
		want     []string
		wantCode int
	}{
		{name: "the projects", args: []string{"get", "projects"}, want: []string{"NAME    SOURCE   REF      FILES   EXECUTIONS   RUNNING   AGE\nsmoke   local    <none>   2       1"}},
		{name: "the executions, by name", args: []string{"get", "ex", "-p", "smoke", "-o", "name"}, want: []string{"execution/first\n"}},
		{name: "the scenarios of one", args: []string{"get", "sc", "-e", "first", "-o", "name"}, want: []string{"scenario/Release publishes the version from the commit\n"}},
		{name: "one execution in full", args: []string{"describe", "ex", "first"}, want: []string{"Name:         first\n", "Project:      smoke\n", "Scope:        2 files, 2 scenarios\n"}},
		{name: "the configuration, no secret", args: []string{"config", "view"}, want: []string{"repository.token", "<sensitive>"}},
		{name: "an execution nothing holds", args: []string{"describe", "ex", "nope"}, want: []string{`execution "nope" not found`}, wantCode: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			out, err := sauronIn(t, home, append(tt.args, "--config", unreachable, "--server", server)...)

			// Assert
			require.Equal(t, tt.wantCode, exitCode(err), out)
			for _, w := range tt.want {
				assert.Contains(t, out, w)
			}
		})
	}
}

// check, stop and remove act through the web API, with its rules.
func TestServeTakesTheActions(t *testing.T) {
	// Arrange
	home := t.TempDir()
	project := filepath.Join(home, "projects", "smoke")
	require.NoError(t, os.CopyFS(project, os.DirFS(projectSmoke)))
	server, stop := serve(t, home)
	t.Cleanup(func() { stop() })
	client := func(args ...string) (string, int) {
		out, err := sauronIn(t, home, append(args, "--config", unreachable, "--server", server)...)
		return out, exitCode(err)
	}
	resp, err := http.Post(server+"api/v1/execution", "application/json", strings.NewReader(`{"name":"first","project":"smoke","maximumConcurrency":2}`))
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	// Act, then assert, step by step
	out, code := client("check", "-p", "smoke")
	assert.Equal(t, 0, code, out)
	assert.Equal(t, "OK\n", out)

	out, code = client("remove", "project", "smoke")
	assert.Equal(t, 64, code, out)
	assert.Contains(t, out, "the input is not a terminal: give -y")

	out, code = client("stop", "execution", "first", "-y")
	if code == 0 {
		assert.Equal(t, "execution/first stopping\n", out)
	} else {
		assert.Contains(t, out, "execution first already ended", "it may end before the stop arrives")
	}
	require.Eventually(t, func() bool {
		out, _ := client("get", "ex", "-p", "smoke", "-o", "yaml")
		return !strings.Contains(out, "state: RUNNING") && !strings.Contains(out, "state: CANCELLING") && !strings.Contains(out, "state: STARTING")
	}, time.Minute, 200*time.Millisecond)

	out, code = client("remove", "execution", "first", "-y")
	assert.Equal(t, 0, code, out)
	assert.Equal(t, "execution/first removed\n", out)

	out, code = client("remove", "project", "smoke", "-y")
	assert.Equal(t, 0, code, out)
	assert.Equal(t, "project/smoke removed\n", out)
	assert.NoDirExists(t, project)
}

// run -p hands the run to the server, which keeps it and lists it.
func TestRunAProjectOnTheServer(t *testing.T) {
	// Arrange
	home := t.TempDir()
	require.NoError(t, os.CopyFS(filepath.Join(home, "projects", "smoke"), os.DirFS(projectSmoke)))
	server, stop := serve(t, home)
	t.Cleanup(func() { stop() })
	report := filepath.Join(t.TempDir(), "report")

	// Act
	out, err := sauronIn(t, home, "run", "-p", "smoke", "--name", "first", "-t", "release.feature", "--server", server, "--report", report)

	// Assert
	// The repository is unreachable, so the scenario fails.
	require.Equal(t, 1, exitCode(err), out)
	assert.Contains(t, out, "first: 1 scenario in 1 group\n")
	assert.Contains(t, out, "✗ FAILED    0 passed, 1 failed in ")
	assert.Contains(t, out, "Report: "+report+"\n")
	assert.FileExists(t, filepath.Join(report, "overview.yaml"))
	listed, err := sauronIn(t, home, "get", "ex", "-p", "smoke", "--server", server, "-o", "name")
	require.NoError(t, err, listed)
	assert.Equal(t, "execution/first\n", listed)
}

// With no server, run -p runs in its own process and keeps the execution in home, where the server lists it.
func TestRunAProjectWithNoServerKeepsIt(t *testing.T) {
	// Arrange
	home := t.TempDir()
	require.NoError(t, os.CopyFS(filepath.Join(home, "projects", "smoke"), os.DirFS(projectSmoke)))
	require.NoError(t, os.WriteFile(filepath.Join(home, "configuration.yaml"), []byte(readFile(t, unreachable)), 0o600))

	// Act
	out, err := sauronIn(t, home, "run", "-p", "smoke", "--name", "offline", "--server", "http://127.0.0.1:"+freePort(t))

	// Assert
	require.Equal(t, 1, exitCode(err), out)
	assert.Contains(t, out, "✗ FAILED    0 passed, 2 failed in ")
	assert.Contains(t, out, "Report: "+home)
	assert.NoFileExists(t, filepath.Join(home, "sauron.lock"), "the run frees home when it ends")
	server, stop := serve(t, home)
	t.Cleanup(func() { stop() })
	listed, err := sauronIn(t, home, "get", "ex", "-p", "smoke", "--server", server, "-o", "name")
	require.NoError(t, err, listed)
	assert.Equal(t, "execution/offline\n", listed)
}

// retry runs a finished execution again under a new name, and logs reads an execution's log.
func TestRetryAndLogsOnTheServer(t *testing.T) {
	// Arrange
	home := t.TempDir()
	require.NoError(t, os.CopyFS(filepath.Join(home, "projects", "smoke"), os.DirFS(projectSmoke)))
	server, stop := serve(t, home)
	t.Cleanup(func() { stop() })
	out, err := sauronIn(t, home, "run", "-p", "smoke", "--name", "first", "--server", server)
	require.Equal(t, 1, exitCode(err), out)

	// Act
	retried, retryErr := sauronIn(t, home, "retry", "execution", "first", "--server", server)
	planned, planErr := sauronIn(t, home, "retry", "execution", "first", "-l", "status=failed", "--name", "failed-only", "--dry-run", "--server", server)
	logs, logsErr := sauronIn(t, home, "logs", "-e", "first", "-p", "smoke", "--server", server)
	followed, followErr := sauronIn(t, home, "logs", "-e", "first", "-f", "--server", server)
	listed, listErr := sauronIn(t, home, "get", "ex", "-p", "smoke", "--server", server, "-o", "name")

	// Assert
	require.Equal(t, 1, exitCode(retryErr), retried)
	assert.Contains(t, retried, "first-retry-1: same scope and parameters as first, 2 scenarios in ")
	assert.Contains(t, retried, "✗ FAILED    0 passed, 2 failed in ")
	require.NoError(t, planErr, planned)
	assert.Contains(t, planned, "failed-only: 2 scenarios in ")
	assert.Contains(t, planned, "Nothing was started: --dry-run.\n")
	require.NoError(t, logsErr, logs)
	require.NoError(t, followErr, followed)
	assert.Equal(t, logs, followed, "following a finished execution prints its log and ends")
	require.NoError(t, listErr, listed)
	assert.Equal(t, "execution/first-retry-1\nexecution/first\n", listed)
}

// With no server, retry runs in its own process and keeps the new execution in home, as run -p does.
func TestRetryWithNoServerKeepsIt(t *testing.T) {
	// Arrange
	home := t.TempDir()
	require.NoError(t, os.CopyFS(filepath.Join(home, "projects", "smoke"), os.DirFS(projectSmoke)))
	require.NoError(t, os.WriteFile(filepath.Join(home, "configuration.yaml"), []byte(readFile(t, unreachable)), 0o600))
	nowhere := "http://127.0.0.1:" + freePort(t)
	out, err := sauronIn(t, home, "run", "-p", "smoke", "--name", "offline", "-t", "release.feature", "--server", nowhere)
	require.Equal(t, 1, exitCode(err), out)

	// Act
	retried, retryErr := sauronIn(t, home, "retry", "execution", "offline", "--name", "again", "--server", nowhere)

	// Assert
	require.Equal(t, 1, exitCode(retryErr), retried)
	assert.Contains(t, retried, "again: same scope and parameters as offline, 1 scenario in 1 group\n")
	assert.NoFileExists(t, filepath.Join(home, "sauron.lock"))
}

// One process writes to home: a server and an in-process run refuse a home another live process holds.
func TestHomeHasOneWriter(t *testing.T) {
	// Arrange
	home := t.TempDir()
	holder := strconv.Itoa(os.Getpid())
	require.NoError(t, os.WriteFile(filepath.Join(home, "sauron.lock"), []byte(holder+" run\n"), 0o600))

	// Act
	served, serveErr := sauronIn(t, home, "serve", "--config", unreachable, "--port", freePort(t), "--no-browser")
	ran, runErr := sauronIn(t, home, "run", "-p", "smoke", "--name", "x", "--server", "http://127.0.0.1:"+freePort(t))

	// Assert
	require.Equal(t, 2, exitCode(serveErr), served)
	assert.Contains(t, served, "Sauron home is in use by `sauron run` (pid "+holder+")")
	require.Equal(t, 69, exitCode(runErr), ran)
	assert.Contains(t, ran, "and Sauron home is in use by `sauron run` (pid "+holder+")")
}

func TestAReadWithNoServerIsUnreachable(t *testing.T) {
	out, err := sauron(t, "get", "projects", "--config", unreachable, "--server", "http://127.0.0.1:"+freePort(t))
	require.Equal(t, 69, exitCode(err), out)
	assert.Contains(t, out, "cannot reach Sauron at http://127.0.0.1:")
	assert.Contains(t, out, `Start it with "sauron serve"`)
}

func TestTheServerIsNoLongerTheRoot(t *testing.T) {
	out, err := sauron(t)
	require.NoError(t, err, out)
	assert.Contains(t, out, "sauron serve starts the web app")
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		want     []string
		absent   []string
		wantCode int
	}{
		{
			name: "a project: each of its feature files",
			args: []string{"check", "--config", unreachable, "-d", projectSmoke},
			want: []string{"OK\n"},
		},
		{
			name: "one feature of a project given directly",
			args: []string{"check", "--config", unreachable, "-d", projectSmoke + "/release.feature"},
			want: []string{"OK\n"},
		},
		{
			name: "a project with a folder: a deeper or hidden folder's broken file is never read",
			args: []string{"check", "--config", unreachable, "-d", projectFolders},
			want: []string{"OK\n"},
		},
		{
			name:     "singleton feature with a syntax error",
			args:     []string{"check", "--config", unreachable, "-d", singletonBroken},
			want:     []string{"INVALID\nbroken.feature:5 SYNTAX "},
			wantCode: 1,
		},
		{
			name: "a step no sentence matches",
			args: []string{"check", "--config", unreachable, "-d", singletonUndefined},
			// The folder is the project: broken.feature is deselected, so it is listed but does not decide the state.
			want:     []string{"INVALID\n", "undefined.feature:4 UNDEFINED-STEP "},
			wantCode: 1,
		},
		{
			name: "a preset tag that names no preset: its scenario runs on the shared values",
			args: []string{"check", "--config", unreachable, "-d", projectPresets},
			// INVALID comes from runtime.preset.yaml, the next case.
			want:     []string{"INVALID\n"},
			absent:   []string{"presets/unknown.feature"},
			wantCode: 1,
		},
		{
			name: "a preset value that names a run-time field",
			args: []string{"check", "--config", unreachable, "-d", projectPresets},
			want: []string{
				"INVALID\n",
				`presets/runtime.preset.yaml INVALID-PRESET parameter "version": runtime: dynamic value "{{ .Git.Branch }}": .Git.Branch is known only to a run: a preset names only .Configuration, .HTTP.Servers and .Date`,
			},
			wantCode: 1,
		},
		{
			name:     "one path only",
			args:     []string{"check", "-d", projectSmoke, singletonBroken},
			want:     []string{"unknown command"},
			wantCode: 64,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := sauron(t, tt.args...)
			require.Equal(t, tt.wantCode, exitCode(err), out)
			for _, w := range tt.want {
				assert.Contains(t, out, w)
			}
			for _, a := range tt.absent {
				assert.NotContains(t, out, a)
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
	out, err := sauron(t, "run", "--config", unreachable, "--name", "it", "-v", "--set", "unused_secret=p4ram-value", "-d", projectSmoke, "--report", report)

	// Assert
	// The repository is unreachable, so every scenario fails.
	require.Equal(t, 1, exitCode(err), out)
	assert.Contains(t, out, "✗ FAILED    0 passed, 2 failed in ")
	assert.Contains(t, out, "Report: "+report)
	assert.Regexp(t, finishedLine("Deploy waits for a manual trigger", "FAILED"), out)
	assert.Regexp(t, finishedLine("Release publishes the version from the commit", "FAILED"), out)
	run := readFile(t, filepath.Join(report, "overview.yaml"))
	assert.Regexp(t, `(?m)^kind: ExecutionReport$`, run)
	assert.Regexp(t, `(?m)^state: FAILED$`, run)
	assert.Contains(t, run, "parameters: {project: group/app, unused_secret: p4ram-value, version: 1.0.0}", "a parameter is not a secret; the project's defaults fill the others")
	for _, dir := range scenarios {
		assert.Regexp(t, `(?m)^state: FAILED$`, readFile(t, filepath.Join(dir, "scenario.yaml")))
		assert.FileExists(t, filepath.Join(dir, "bdd.txt"))
		assert.NoFileExists(t, filepath.Join(dir, "logs.jsonl"), "at info a scenario logs nothing, so the file is never created")
	}
	bdd := readFile(t, filepath.Join(scenarios[0], "bdd.txt"))
	assert.Contains(t, bdd, "Scenario: Deploy waits for a manual trigger")
	assert.Contains(t, bdd, `  And the branch "develop"`, "a step's keyword as written")
}

func TestRunSelectsScenarios(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "a whole file", args: []string{"-t", "release.feature"}, want: "0 passed, 1 failed"},
		{name: "a scenario by name", args: []string{"-t", "merge_request.feature:Deploy waits for a manual trigger"}, want: "0 passed, 1 failed"},
		{name: "two entries", args: []string{"-t", "release.feature", "-t", "merge_request.feature"}, want: "0 passed, 2 failed"},
		{name: "none: everything", want: "0 passed, 2 failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			args := append([]string{"run", "--config", unreachable, "--name", "it", "-d", projectSmoke}, tt.args...)

			// Act
			out, err := sauron(t, args...)

			// Assert
			require.Equal(t, 1, exitCode(err), out)
			assert.Contains(t, out, tt.want)
		})
	}
}

func TestRunReadsAFolderOneLevelDown(t *testing.T) {
	// Arrange
	report := filepath.Join(t.TempDir(), "report")

	// Act
	out, err := sauron(t, "run", "--config", unreachable, "--name", "it", "-v", "-d", projectFolders, "--report", report)

	// Assert
	// The repository is unreachable, so every scenario fails; the broken files are never read.
	require.Equal(t, 1, exitCode(err), out)
	assert.Contains(t, out, "✗ FAILED    0 passed, 3 failed in ")
	assert.Regexp(t, finishedLine("Sub a", "FAILED"), out)
	for _, dir := range [][]string{{"a", "Root-a"}, {"sub", "a"}, {"sub", "a.feature", "Sub-a"}} {
		scenario := filepath.Join(append([]string{report, "folders"}, dir...)...)
		assert.Regexp(t, `(?m)^state: FAILED$`, readFile(t, filepath.Join(scenario, "scenario.yaml")))
	}
}

func TestRunSelectsAFolderFile(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		want     string
		wantCode int
	}{
		{name: "a folder's file by its path", args: []string{"-t", "sub/a.feature"}, want: "0 passed, 1 failed", wantCode: 1},
		{name: "a folder's scenario by name", args: []string{"-t", "sub/a.feature:Sub a"}, want: "0 passed, 1 failed", wantCode: 1},
		{name: "a bare name is the root's file only", args: []string{"-t", "a.feature"}, want: "0 passed, 1 failed", wantCode: 1},
		{name: "a folder", args: []string{"-t", "sub/"}, want: "0 passed, 1 failed", wantCode: 1},
		{name: "a backslash", args: []string{"-t", `sub\a.feature`}, want: "no feature file of the project is there", wantCode: 1},
		{name: "a parent", args: []string{"-t", "../x.feature"}, want: "no feature file of the project is there", wantCode: 1},
		{name: "two folders down", args: []string{"-t", "a/b/c.feature"}, want: "no feature file of the project is there", wantCode: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			args := append([]string{"run", "--config", unreachable, "--name", "it", "-d", projectFolders}, tt.args...)

			// Act
			out, err := sauron(t, args...)

			// Assert
			require.Equal(t, tt.wantCode, exitCode(err), out)
			assert.Contains(t, out, tt.want)
		})
	}
}

func TestRunRefusesAScenarioNothingMatches(t *testing.T) {
	out, err := sauron(t, "run", "--config", unreachable, "--name", "it", "-t", "release.feature:Nope", "-d", projectSmoke)
	require.Equal(t, 1, exitCode(err), out)
	assert.Contains(t, out, `no scenario named "Nope" in release.feature`)
}

func TestRunRefusesGitFlagsOnALocalProject(t *testing.T) {
	out, err := sauron(t, "run", "--config", unreachable, "--name", "it", "--ref", "main", "-d", projectSmoke)
	require.Equal(t, 64, exitCode(err), out)
	assert.Contains(t, out, "--ref and --path take --git")
}

// A bare repository holding the smoke project on main, under sub when it is not empty.
func bareRepository(t *testing.T, sub string) string {
	t.Helper()
	work, bare := t.TempDir(), filepath.Join(t.TempDir(), "smoke.git")
	require.NoError(t, os.CopyFS(filepath.Join(work, sub), os.DirFS(projectSmoke)))
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "."},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "smoke"},
		{"clone", "-q", "--bare", ".", bare},
	} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = work
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	return bare
}

func TestRunAGitProjectWritesNothingInHome(t *testing.T) {
	tests := []struct {
		name string
		sub  string
		args []string
		want string
	}{
		{name: "the whole repository", args: []string{"--ref", "main"}, want: "0 passed, 2 failed"},
		{name: "a sub-path and a scenario", sub: "apps/smoke", args: []string{"--path", "apps/smoke", "-t", "release.feature"}, want: "0 passed, 1 failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home, report := t.TempDir(), filepath.Join(t.TempDir(), "report")
			args := append([]string{"run", "--config", unreachable, "--name", "it", "--git", bareRepository(t, tt.sub), "--report", report}, tt.args...)

			// Act
			out, err := sauronIn(t, home, args...)

			// Assert
			require.Equal(t, 1, exitCode(err), out)
			assert.Contains(t, out, tt.want)
			assert.FileExists(t, filepath.Join(report, "overview.yaml"))
			assert.NoDirExists(t, filepath.Join(home, "executions"), "sauron run writes no web history")
			assert.NoDirExists(t, filepath.Join(home, "projects"), "sauron run adds no project")
		})
	}
}

func TestRunALocalProjectWritesNothingInHome(t *testing.T) {
	// Arrange
	home := t.TempDir()

	// Act
	out, err := sauronIn(t, home, "run", "--config", unreachable, "--name", "it", "-d", projectSmoke)

	// Assert
	require.Equal(t, 1, exitCode(err), out)
	assert.NoDirExists(t, filepath.Join(home, "executions"))
	assert.NoDirExists(t, filepath.Join(home, "projects"))
}

func TestRunRefusesAParameterItsTypeRefuses(t *testing.T) {
	// Arrange
	report := filepath.Join(t.TempDir(), "report")

	// Act
	out, err := sauron(t, "run", "--config", unreachable, "--name", "it", "--set", "project=Group/App", "-d", projectSmoke, "--report", report)

	// Assert
	require.Equal(t, 1, exitCode(err), out)
	assert.Contains(t, out, "the run cannot start: parameters.project: does not match ^[a-z]+/[a-z]+$")
	assert.NotRegexp(t, `(?m)^FAILED `, out)
	assert.NoDirExists(t, report)
}

func TestRunRefusesAPresetValueItsTypeRefuses(t *testing.T) {
	// Arrange
	report := filepath.Join(t.TempDir(), "report")

	// Act
	out, err := sauron(t, "run", "--config", unreachable, "--name", "it", "-t", "deploy.feature", "-d", projectPresets, "--report", report)

	// Assert
	require.Equal(t, 1, exitCode(err), out)
	assert.Contains(t, out, `presets/bad.preset.yaml INVALID-PRESET parameter "project": does not match ^[a-z]+/[a-z]+$`)
	assert.NotRegexp(t, `(?m)^FAILED `, out)
	assert.NoDirExists(t, report)
}

func TestRunRefusesAnInvalidFeature(t *testing.T) {
	// Arrange
	report := filepath.Join(t.TempDir(), "report")

	// Act
	out, err := sauron(t, "run", "--config", unreachable, "--name", "it", "-d", singletonUndefined, "--report", report)

	// Assert
	require.Equal(t, 1, exitCode(err), out)
	assert.Contains(t, out, "INVALID\n")
	assert.Contains(t, out, "UNDEFINED-STEP")
	assert.NotRegexp(t, `(?m)^FAILED `, out)
	assert.NoDirExists(t, report)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

// A zip archive holding bin/app and VERSION.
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

// Matches -v's row of the scenario named name, ended with status.
func finishedLine(name, status string) string {
	return fmt.Sprintf(`(?m)^%s +\S+ +%s +\S+$`, regexp.QuoteMeta(name), status)
}

func TestRunDownloadsAndChecksAFile(t *testing.T) {
	tests := []struct {
		name string
		sums func(archive []byte) string
		want []string
		// Held by the report's overview.yaml.
		wantReport string
		wantErr    bool
	}{
		{
			name: "the archive matches its checksum file",
			sums: func(archive []byte) string {
				sum := sha256.Sum256(archive)
				return hex.EncodeToString(sum[:]) + "  app.zip\n"
			},
			want: []string{finishedLine("A downloaded archive matches its checksum file and holds the release", "PASSED"), `✓ PASSED    1 passed in `},
		},
		{
			name:       "the archive does not match its checksum file",
			sums:       func([]byte) string { return hex.EncodeToString(make([]byte, sha256.Size)) + "  app.zip\n" },
			want:       []string{finishedLine("A downloaded archive matches its checksum file and holds the release", "FAILED"), `✗ FAILED    0 passed, 1 failed in `},
			wantReport: "app.zip has the sha256 checksum",
			wantErr:    true,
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
			report := t.TempDir()

			// Act
			out, err := sauron(t, "run", "--config", unreachable, "--name", "it", "-v", "--set", "base="+srv.URL, "-d", singletonDownload, "--report", report)

			// Assert
			if tt.wantErr {
				require.Error(t, err, out)
			} else {
				require.NoError(t, err, out)
			}
			for _, w := range tt.want {
				assert.Regexp(t, w, out)
			}
			assert.Contains(t, readFile(t, filepath.Join(report, "overview.yaml")), tt.wantReport)
			assert.Equal(t, int32(1), downloads.Load(), "a URL is downloaded once per scenario")
		})
	}
}

func TestShowVocabulary(t *testing.T) {
	tests := []struct {
		name   string
		format string
		want   string
	}{
		{name: "json", format: "json", want: `"kind": "Vocabulary"`},
		{name: "yaml", format: "yaml", want: "kind: Vocabulary"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			out, err := sauron(t, "show", "vocabulary", "--config", unreachable, "--format", tt.format)

			// Assert
			require.NoError(t, err, out)
			assert.Contains(t, out, tt.want)
		})
	}
}

func TestExportVocabularyToAFilePrintsNothing(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "v.yaml")

	// Act
	out, err := sauron(t, "export", "vocabulary", "--config", unreachable, "--format", "yaml", path)

	// Assert
	require.NoError(t, err, out)
	assert.Empty(t, out)
	assert.Contains(t, readFile(t, path), "kind: Vocabulary")
}

func TestExportVocabularyWithoutAPathPrintsTheDocument(t *testing.T) {
	out, err := sauron(t, "export", "vocabulary", "--config", unreachable, "--format", "yaml")
	require.NoError(t, err, out)
	assert.Contains(t, out, "kind: Vocabulary")
}

func TestVocabularyCommandIsGone(t *testing.T) {
	out, err := sauron(t, "vocabulary", "--config", unreachable)
	require.Equal(t, 64, exitCode(err), out)
	assert.Contains(t, out, "unknown command")
}

func TestExportCommandsPrintsEveryCommand(t *testing.T) {
	out, err := sauron(t, "export", "commands", "--format", "yaml")
	require.NoError(t, err, out)
	assert.Contains(t, out, "kind: Commands\n")
	assert.Contains(t, out, "path: sauron run\n")
}

func TestExportConfigurationPrintsNoSecret(t *testing.T) {
	// Arrange
	t.Setenv("SAURON_REPOSITORY_TOKEN", "canary-7f3")

	// Act
	out, err := sauron(t, "export", "configuration", "--format", "yaml")

	// Assert
	require.NoError(t, err, out)
	assert.NotContains(t, out, "canary-7f3")
	assert.Contains(t, out, "secret: true\n")
}

func TestExportConfigurationRefusesAConfigFlag(t *testing.T) {
	out, err := sauron(t, "export", "configuration", "--config", "x")
	require.Equal(t, 64, exitCode(err), out)
	assert.Contains(t, out, "unknown flag: --config")
}

// The agent reads stdout as the protocol: every line on it is JSON-RPC, and a closed stdin ends sauron mcp with 0.
func TestMCPServesToolsOverStdio(t *testing.T) {
	// Arrange
	port := freePort(t)
	cmd := exec.CommandContext(t.Context(), binary(t), "mcp", "--config", unreachable, "--port", port)
	cmd.Env = append(os.Environ(), "SAURON_HOME="+t.TempDir())
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	lines := bufio.NewScanner(stdout)
	lines.Buffer(nil, 1<<20)
	send := func(msg string) {
		_, err := io.WriteString(stdin, msg+"\n")
		require.NoError(t, err)
	}
	receive := func(id int) map[string]any {
		for lines.Scan() {
			var msg map[string]any
			require.NoError(t, json.Unmarshal(lines.Bytes(), &msg), "a line on stdout is not JSON: %q", lines.Text())
			require.Equal(t, "2.0", msg["jsonrpc"])
			if msg["id"] == float64(id) {
				return msg
			}
		}
		require.FailNow(t, "stdout ended before the response", "id %d; stderr: %s", id, errOut.String())
		return nil
	}

	// Act
	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1.0.0"}}}`)
	receive(1)
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	send(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	tools := receive(2)
	require.NoError(t, stdin.Close())
	rest, readErr := io.ReadAll(stdout)
	waitErr := cmd.Wait()

	// Assert
	result, ok := tools["result"].(map[string]any)
	require.True(t, ok, "tools/list: %v", tools)
	assert.Len(t, result["tools"], 25)
	require.NoError(t, readErr)
	assert.Empty(t, rest)
	assert.NoError(t, waitErr, errOut.String())
}

// A port of 127.0.0.1 nothing listens on once it returns.
func freePort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	require.NoError(t, ln.Close())
	return port
}

// The exit status of the process that returned err: 0 for nil, -1 when it did not exit.
func exitCode(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	if err != nil {
		return -1
	}
	return 0
}
