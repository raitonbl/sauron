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

// Gives the tests an empty home, so no command reads the developer's host files (~/.m2/settings.xml,
// ~/.npmrc, ...). The test binary is also its own plugin: started by Sauron, it finds the
// handshake's cookie and runs only TestServePlugin.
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

func writeConfig(t *testing.T, spec string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sauron.yaml")
	require.NoError(t, os.WriteFile(path, []byte(testConfigHeader+spec), 0o600))
	return path
}

type workspace struct {
	collection string
	cfg        string
}

// Its repository is a local port nothing listens on: a scenario that calls it fails at once.
func newWorkspace(t *testing.T) workspace {
	t.Helper()
	cfg := writeConfig(t, specLocalRepository)
	dir := filepath.Dir(cfg)
	w := workspace{collection: filepath.Join(dir, "smoke"), cfg: cfg}
	require.NoError(t, os.MkdirAll(w.collection, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(w.collection, "deploy.feature"), []byte("Feature: x\n  Scenario: Deploy waits\n    Given the project \"group/x\"\n"), 0o600))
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

func execute(t *testing.T, c *cobra.Command, args ...string) (string, error) {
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
func tableScenario(path string, line int64, name, group string, steps ...string) service.Scenario {
	pickle := &messages.Pickle{Id: fmt.Sprintf("%s:%d", path, line), Name: name, Location: &messages.Location{Line: line}}
	planned := service.Scenario{Group: group, StepKeywords: make([]string, 0, len(steps))}
	for i, step := range steps {
		keyword, text, _ := strings.Cut(step, " ")
		planned.StepKeywords = append(planned.StepKeywords, keyword)
		pickle.Steps = append(pickle.Steps, &messages.PickleStep{Id: fmt.Sprintf("%s.%d", pickle.Id, i), Text: text})
	}
	planned.Pickle = service.SourcedPickle{Source: service.FeatureSource{Path: path}, Pickle: pickle}
	return planned
}

func runStartedEvent(planned ...service.Scenario) service.RunStartedEvent {
	return service.RunStartedEvent{RunID: "run-1", At: epoch, Scenarios: planned}
}

func scenarioStartedEvent(p service.Scenario, at time.Duration) service.ScenarioStartedEvent {
	return service.ScenarioStartedEvent{Scenario: p.Pickle, TraceID: "trace-1", At: epochPlus(at)}
}

func stepStartedEvent(p service.Scenario, index int, at time.Duration) service.StepStartedEvent {
	return service.StepStartedEvent{Scenario: p.Pickle, Index: index, At: epochPlus(at)}
}

func stepFinishedEvent(p service.Scenario, index int, status service.StepStatus, err error, at time.Duration) service.StepFinishedEvent {
	return service.StepFinishedEvent{Scenario: p.Pickle, Index: index, Status: status, Err: err, At: epochPlus(at)}
}

func scenarioFinishedEvent(result service.ScenarioResult, at time.Duration) service.ScenarioFinishedEvent {
	return service.ScenarioFinishedEvent{Result: result, At: epochPlus(at)}
}

func runDrainingEvent(at time.Duration) service.RunDrainingEvent {
	return service.RunDrainingEvent{At: epochPlus(at)}
}

var repository = config.Repository{Kind: config.KindGitHub, Token: "t"}

// Stands in for what the application gives every graph, with a silent logger, a no-op tracer and no relay.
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

// baseGraph with the telemetry of telemetry.WithTracing in place of the silent logger and the no-op tracer.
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

// The pool tree as the application builds it, with scenario and plugin subpools of two workers.
func pools() fx.Option {
	newHookedAppPondPool := func(lc fx.Lifecycle) pond.Pool {
		p := newAppPondPool()
		lc.Append(fx.StopHook(p.StopAndWait))
		return p
	}
	newSubpool := func(size int) func(pond.Pool) pond.Pool {
		return func(appPondPool pond.Pool) pond.Pool { return appPondPool.NewSubpool(size) }
	}
	return fx.Provide(
		fx.Annotate(newHookedAppPondPool, fx.ResultTags(`name:"appPondPool"`)),
		fx.Annotate(newSubpool(2), fx.ParamTags(`name:"appPondPool"`), fx.ResultTags(`name:"scenarioPondPool"`)),
		fx.Annotate(newSubpool(2), fx.ParamTags(`name:"appPondPool"`), fx.ResultTags(`name:"pluginPondPool"`)),
		fx.Annotate(newSubpool(0), fx.ParamTags(`name:"appPondPool"`), fx.ResultTags(`name:"suitePondPool"`)),
	)
}

func newAppPondPool() pond.Pool {
	return pond.NewPool(0, pond.WithoutPanicRecovery())
}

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
