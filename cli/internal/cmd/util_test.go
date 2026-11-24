package cmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

const testConfigHeader = "apiVersion: sauron.delfimarime.github.io/v1alpha1\nkind: Configuration\n"

const (
	specGitLab = `spec:
  repository:
    kind: gitlab
    url: https://gitlab.local
`
	specLocalRepository = `spec:
  repository:
    kind: gitlab
    url: http://127.0.0.1:1
    token: unused
  engines:
    ci:
      $ref: repository
      default: true
  execution:
    concurrency: 2
`
	specTokenless = specGitLab + `  engines:
    ci:
      $ref: repository
      default: true
`
	specTwoEngines = `spec:
  repository:
    kind: gitlab
    url: https://gitlab.local
    token: t
  engines:
    ci:
      $ref: repository
      default: true
    argo:
      kind: argo-workflows
      url: https://argo.local
      namespace: ci
      refParameter: git-ref
`
)

// TestMain gives the tests an empty home, so a command that loads the configuration reads none of
// the developer's host files (~/.m2/settings.xml, ~/.npmrc, ...). A test that needs one sets HOME.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "sauron-cmd-home-")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(home) }()
	_ = os.Setenv("HOME", home)
	for _, name := range []string{"NETRC", "MAVEN_SETTINGS", "NPM_CONFIG_USERCONFIG", "XDG_CONFIG_HOME"} {
		_ = os.Unsetenv(name)
	}
	m.Run()
}

var (
	build    = config.BuildInfo{Name: "sauron", Version: "0.0.1-SNAPSHOT", Hash: "abc"}
	errBoom  = errors.New("boom")
	errWrite = errors.New("broken pipe")
)

// writeConfig writes a configuration of spec under a new temporary directory and
// returns its path.
func writeConfig(t *testing.T, spec string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sauron.yaml")
	require.NoError(t, os.WriteFile(path, []byte(testConfigHeader+spec), 0o600))
	return path
}

// workspace is a directory on the operating system's filesystem holding one book, a
// configuration file and where logs go.
type workspace struct {
	book string
	cfg  string
	logs string
}

// newWorkspace writes a book of one feature file and a configuration file under a
// temporary directory. Its repository is a local port nothing listens on: a scenario
// binds its steps against it, and one that calls it fails at once.
func newWorkspace(t *testing.T) workspace {
	t.Helper()
	cfg := writeConfig(t, specLocalRepository)
	dir := filepath.Dir(cfg)
	w := workspace{book: filepath.Join(dir, "smoke"), cfg: cfg, logs: filepath.Join(dir, "logs")}
	require.NoError(t, os.MkdirAll(w.book, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(w.book, "deploy.feature"), []byte("Feature: x\n  Scenario: Deploy waits\n    Given a\n"), 0o600))
	return w
}

// newTokenlessConfig writes a configuration whose repository has no token and whose
// engine is its own CI, and returns its path. The environment's token is cleared so it stays so.
func newTokenlessConfig(t *testing.T) string {
	t.Helper()
	t.Setenv("SAURON_REPOSITORY_TOKEN", "")
	return writeConfig(t, specTokenless)
}

// assertOneLineError checks the command failed with err alone: one line on its error
// output, with no usage and no trace of the graph (Fx's event log).
func assertOneLineError(t *testing.T, errOut string, err error, want string) {
	t.Helper()
	assert.ErrorContains(t, err, want)
	assert.Equal(t, "Error: "+err.Error()+"\n", errOut)
	assert.NotContains(t, errOut, "[Fx]")
}

// execute runs the command c with args, as the binary would, and returns its output.
// The logger only reports errors, to keep the test's output readable.
func execute(t *testing.T, c *cobra.Command, args ...string) (string, error) {
	t.Helper()
	r := executeWithErr(t, c, args...)
	return r.out, r.err
}

// executed is what a command wrote to its output and to its error output, and its error.
type executed struct {
	out, errOut string
	err         error
}

// executeWithErr is execute that also returns what the command wrote to its error output.
func executeWithErr(t *testing.T, c *cobra.Command, args ...string) executed {
	t.Helper()
	t.Setenv("SAURON_LOG_LEVEL", "error")
	var stdout, stderr bytes.Buffer
	c.SetOut(&stdout)
	c.SetErr(&stderr)
	c.SetArgs(args)
	err := c.ExecuteContext(t.Context())
	return executed{out: stdout.String(), errOut: stderr.String(), err: err}
}

// newWriter returns an output that keeps what is written to it and answers err.
func newWriter(t *testing.T, err error) (*MockBasedWriter, *bytes.Buffer) {
	t.Helper()
	var written bytes.Buffer
	w := &MockBasedWriter{}
	w.On("Write", mock.Anything).Run(func(args mock.Arguments) { written.Write(args.Get(0).([]byte)) }).Return(0, err)
	return w, &written
}
