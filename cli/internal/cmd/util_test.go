package cmd

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

const testConfigHeader = "apiVersion: sauron.raitonbl.github.io/v1\nkind: Configuration\n"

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

// Gives the tests an empty home, and SAURON_HOME unset so Sauron's home is under it, so no command reads the
// developer's host files (~/.m2/settings.xml, ~/.npmrc, ...) or configuration file, and a free web port, so a server the tests start does not meet one on the default. The test binary
// is also its own plugin: started by Sauron, it finds the handshake's cookie and runs only TestServePlugin.
func TestMain(m *testing.M) {
	if servingPlugin() {
		flag.Parse()
		_ = flag.Set("test.run", "^TestServePlugin$")
	}
	home, err := os.MkdirTemp("", "sauron-cmd-home-")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(home) }()
	_ = os.Setenv("HOME", home)
	for _, name := range []string{"NETRC", "MAVEN_SETTINGS", "NPM_CONFIG_USERCONFIG", "XDG_CONFIG_HOME", "SAURON_HOME"} {
		_ = os.Unsetenv(name)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("SAURON_WEB_PORT", strconv.Itoa(ln.Addr().(*net.TCPAddr).Port))
	_ = ln.Close()
	m.Run()
}

var (
	build    = config.BuildInfo{Name: "sauron", Version: "1.0.0-SNAPSHOT", Hash: "abc"}
	errBoom  = errors.New("boom")
	errWrite = errors.New("broken pipe")
	update   = flag.Bool("update", false, "rewrite the exported documents' samples under testdata")
)

// The document out validated against the JSON Schema at path.
func validateAgainstSchema(t *testing.T, path, out string) error {
	t.Helper()
	abs, err := filepath.Abs(path)
	require.NoError(t, err)
	schema, err := jsonschema.NewCompiler().Compile(abs)
	require.NoError(t, err)
	instance, err := jsonschema.UnmarshalJSON(strings.NewReader(out))
	require.NoError(t, err)
	return schema.Validate(instance)
}

// The sample at path equals got; with -update, got is written there first.
func assertMatchesSample(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		require.NoError(t, os.WriteFile(path, []byte(got), 0o600))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), got)
}

func writeConfig(t *testing.T, spec string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sauron.yaml")
	require.NoError(t, os.WriteFile(path, []byte(testConfigHeader+spec), 0o600))
	return path
}

type workspace struct {
	project string
	cfg     string
}

// Its repository answers every request with 404, which the client does not retry: a scenario that calls it fails at once.
func newWorkspace(t *testing.T) workspace {
	t.Helper()
	repository := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(repository.Close)
	cfg := writeConfig(t, strings.Replace(specLocalRepository, "http://127.0.0.1:1", repository.URL, 1))
	dir := filepath.Dir(cfg)
	w := workspace{project: filepath.Join(dir, "smoke"), cfg: cfg}
	require.NoError(t, os.MkdirAll(w.project, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(w.project, "deploy.feature"), []byte("Feature: x\n  Scenario: Deploy waits\n    Given the project \"group/x\"\n"), 0o600))
	return w
}

// Clears the environment's token too, so the repository stays without one.
func newTokenlessConfig(t *testing.T) string {
	t.Helper()
	t.Setenv("SAURON_REPOSITORY_TOKEN", "")
	return writeConfig(t, specTokenless)
}

func assertOneLineError(t *testing.T, errOut string, err error, want string) {
	t.Helper()
	assert.ErrorContains(t, err, want)
	assert.Equal(t, "Error: "+err.Error()+"\n", errOut)
	assert.NotContains(t, errOut, "[Fx]")
}

func executeCommand(t *testing.T, c *cobra.Command, args ...string) (string, error) {
	t.Helper()
	r := executeWithErrOut(t, c, args...)
	return r.out, r.err
}

type commandOutput struct {
	out, errOut string
	err         error
}

// Sets the log level to error, to keep the test's output readable.
func executeWithErrOut(t *testing.T, c *cobra.Command, args ...string) commandOutput {
	t.Helper()
	t.Setenv("SAURON_LOG_LEVEL", "error")
	var stdout, stderr bytes.Buffer
	c.SetOut(&stdout)
	c.SetErr(&stderr)
	c.SetArgs(args)
	err := c.ExecuteContext(t.Context())
	return commandOutput{out: stdout.String(), errOut: stderr.String(), err: err}
}

func newWriter(t *testing.T, err error) (*MockBasedWriter, *bytes.Buffer) {
	t.Helper()
	var written bytes.Buffer
	w := &MockBasedWriter{}
	w.On("Write", mock.Anything).Run(func(args mock.Arguments) { written.Write(args.Get(0).([]byte)) }).Return(0, err)
	return w, &written
}

var epoch = time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)

func epochPlus(d time.Duration) time.Time { return epoch.Add(d) }

// Each step is "<keyword> <text>".
func tableScenario(path string, line int64, name, group string, steps ...string) model.Scenario {
	pickle := &messages.Pickle{Id: fmt.Sprintf("%s:%d", path, line), Name: name, Location: &messages.Location{Line: line}}
	planned := model.Scenario{Group: group, StepKeywords: make([]string, 0, len(steps))}
	for i, step := range steps {
		keyword, text, _ := strings.Cut(step, " ")
		planned.StepKeywords = append(planned.StepKeywords, keyword)
		pickle.Steps = append(pickle.Steps, &messages.PickleStep{Id: fmt.Sprintf("%s.%d", pickle.Id, i), Text: text})
	}
	planned.Pickle = model.SourcedPickle{Source: model.FeatureSource{Path: path}, Pickle: pickle}
	return planned
}

func runStartedEvent(planned ...model.Scenario) model.RunStartedEvent {
	return model.RunStartedEvent{RunID: "run-1", At: epoch, Scenarios: planned}
}

func scenarioStartedEvent(p model.Scenario, at time.Duration) model.ScenarioStartedEvent {
	return model.ScenarioStartedEvent{Scenario: p.Pickle, TraceID: "trace-1", At: epochPlus(at)}
}

func stepStartedEvent(p model.Scenario, index int, at time.Duration) model.StepStartedEvent {
	return model.StepStartedEvent{Scenario: p.Pickle, Index: index, At: epochPlus(at)}
}

func stepFinishedEvent(p model.Scenario, index int, status model.StepStatus, err error, at time.Duration) model.StepFinishedEvent {
	return model.StepFinishedEvent{Scenario: p.Pickle, Index: index, Status: status, Err: err, At: epochPlus(at)}
}

func scenarioFinishedEvent(result model.ScenarioResult, at time.Duration) model.ScenarioFinishedEvent {
	return model.ScenarioFinishedEvent{Result: result, At: epochPlus(at)}
}

func runDrainingEvent(at time.Duration) model.RunDrainingEvent {
	return model.RunDrainingEvent{At: epochPlus(at)}
}

var repository = config.Repository{Kind: config.KindGitHub, Token: "t"}

// A command's graph on the base graph, as execute builds it, with the error output silenced.
func appGraph(cfg config.Configuration, graph fx.Option, opts ...app.Option) fx.Option {
	return fx.Options(
		app.NewFxOption(build, cfg, opts...),
		graph,
		fx.Decorate(fx.Annotate(func() zapcore.WriteSyncer { return zapcore.AddSync(io.Discard) }, fx.ResultTags(`name:"stderr"`))),
	)
}

// The index every project of home holds.
const projectIndex = "apiVersion: sauron.raitonbl.github.io/v1\nkind: Project\nspec:\n  description: smoke\n"

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	return dir
}

func optionsWith(set func(*options)) options {
	o := newOptions(nil)
	set(&o)
	return o
}
