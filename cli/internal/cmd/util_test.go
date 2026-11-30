package cmd

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alitto/pond/v2"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/service"
)

const testConfigHeader = "apiVersion: sauron.raitonbl.github.io/v1alpha1\nkind: Configuration\n"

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

// TestMain gives the tests an empty home, so a command that loads the configuration reads none of
// the developer's host files (~/.m2/settings.xml, ~/.npmrc, ...). A test that needs one sets HOME.
// It also makes the test binary its own plugin: started by Sauron, it finds go-plugin's magic cookie
// and runs only TestServePlugin, so the plugin serves on a test's ctx.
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

// workspace is a directory on the operating system's filesystem holding one collection and a
// configuration file.
type workspace struct {
	collection string
	cfg        string
}

// newWorkspace writes a collection of one feature file and a configuration file under a
// temporary directory. Its repository is a local port nothing listens on: a scenario
// binds its steps against it, and one that calls it fails at once.
func newWorkspace(t *testing.T) workspace {
	t.Helper()
	cfg := writeConfig(t, specLocalRepository)
	dir := filepath.Dir(cfg)
	w := workspace{collection: filepath.Join(dir, "smoke"), cfg: cfg}
	require.NoError(t, os.MkdirAll(w.collection, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(w.collection, "deploy.feature"), []byte("Feature: x\n  Scenario: Deploy waits\n    Given the project \"group/x\"\n"), 0o600))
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

var epoch = time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)

func epochPlus(d time.Duration) time.Time { return epoch.Add(d) }

// tableScenario is a planned scenario of the feature file path at line, in group when it is not
// empty, with one step per "<keyword> <text>".
func tableScenario(path string, line int64, name, group string, steps ...string) service.Scenario {
	pickle := &messages.Pickle{Id: fmt.Sprintf("%s:%d", path, line), Name: name, Location: &messages.Location{Line: line}}
	planned := service.Scenario{Group: group, Keywords: make([]string, 0, len(steps))}
	for i, step := range steps {
		keyword, text, _ := strings.Cut(step, " ")
		planned.Keywords = append(planned.Keywords, keyword)
		pickle.Steps = append(pickle.Steps, &messages.PickleStep{Id: fmt.Sprintf("%s.%d", pickle.Id, i), Text: text})
	}
	planned.Pickle = service.Pickle{Source: service.Source{Path: path}, Pickle: pickle}
	return planned
}

func evRunStarted(planned ...service.Scenario) service.RunStartedEvent {
	return service.RunStartedEvent{RunID: "run-1", At: epoch, Scenarios: planned}
}

func evStarted(p service.Scenario, at time.Duration) service.ScenarioStartedEvent {
	return service.ScenarioStartedEvent{Scenario: p.Pickle, TraceID: "trace-1", At: epochPlus(at)}
}

func evStepStarted(p service.Scenario, index int, at time.Duration) service.StepStartedEvent {
	return service.StepStartedEvent{Scenario: p.Pickle, Index: index, At: epochPlus(at)}
}

func evStepFinished(p service.Scenario, index int, status service.StepStatus, err error, at time.Duration) service.StepFinishedEvent {
	return service.StepFinishedEvent{Scenario: p.Pickle, Index: index, Status: status, Err: err, At: epochPlus(at)}
}

func evFinished(result service.ScenarioResult, at time.Duration) service.ScenarioFinishedEvent {
	return service.ScenarioFinishedEvent{Result: result, At: epochPlus(at)}
}

func evDraining(at time.Duration) service.RunDrainingEvent {
	return service.RunDrainingEvent{At: epochPlus(at)}
}

// repository is what run needs to build its providers.
var repository = config.Repository{Kind: config.KindGitHub, Token: "t"}

// baseGraph is what the application gives every graph: cfg and its mask, a silent logger and error output, a
// no-op tracer provider and its tracer, no relay, an HTTP client and the pool tree. extra adds what one test needs on top.
func baseGraph(cfg config.Configuration, extra ...fx.Option) fx.Option {
	return fx.Options(
		fx.Supply(fx.Annotate(tracenoop.NewTracerProvider(), fx.As(new(trace.TracerProvider)))),
		fx.Supply(fx.Annotate(tracenoop.NewTracerProvider().Tracer(""), fx.As(new(trace.Tracer)))),
		fx.Supply(cfg, config.NewSecretMask(cfg), zap.NewNop(), &http.Client{}),
		fx.Provide(fx.Annotate(func() zapcore.WriteSyncer { return zapcore.AddSync(io.Discard) }, fx.ResultTags(`name:"stderr"`))),
		fx.Provide(func() telemetry.Relay { return nil }),
		pools(),
		fx.Options(extra...),
	)
}

// tracedBaseGraph is baseGraph as app.WithTracing makes it, for the graphs run and each execution are executed with:
// the telemetry of telemetry.WithTracing, its recording tracer and hooks, its *telemetry.TraceFileRouter and the logger
// teeing to it, in place of the silent logger and the no-op tracer, with their error output discarded.
func tracedBaseGraph(cfg config.Configuration, extra ...fx.Option) fx.Option {
	return fx.Options(
		fx.Supply(cfg, config.NewSecretMask(cfg), &http.Client{}),
		fx.Module("telemetry",
			telemetry.NewFxOption(telemetry.WithTracing()),
			fx.Decorate(fx.Annotate(func() zapcore.WriteSyncer { return zapcore.AddSync(io.Discard) }, fx.ResultTags(`name:"stderr"`))),
		),
		pools(),
		fx.Options(extra...),
	)
}

// pools provides the graph's pool tree, as the application builds it: an unbounded app pool, the only one with a
// stop hook, and its scenario, plugin and suite subpools, the first two of two workers.
func pools() fx.Option {
	newStoppedAppPondPool := func(lc fx.Lifecycle) pond.Pool {
		p := newAppPondPool()
		lc.Append(fx.StopHook(p.StopAndWait))
		return p
	}
	newSubpool := func(size int) func(pond.Pool) pond.Pool {
		return func(appPondPool pond.Pool) pond.Pool { return appPondPool.NewSubpool(size) }
	}
	return fx.Provide(
		fx.Annotate(newStoppedAppPondPool, fx.ResultTags(`name:"appPondPool"`)),
		fx.Annotate(newSubpool(2), fx.ParamTags(`name:"appPondPool"`), fx.ResultTags(`name:"scenarioPondPool"`)),
		fx.Annotate(newSubpool(2), fx.ParamTags(`name:"appPondPool"`), fx.ResultTags(`name:"pluginPondPool"`)),
		fx.Annotate(newSubpool(0), fx.ParamTags(`name:"appPondPool"`), fx.ResultTags(`name:"suitePondPool"`)),
	)
}

// newAppPondPool is the app pool as the graph builds it: unbounded, with no panic recovery.
func newAppPondPool() pond.Pool {
	return pond.NewPool(0, pond.WithoutPanicRecovery())
}

// writeFiles writes files, by slash-separated path, under a new temporary directory and
// returns it.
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
