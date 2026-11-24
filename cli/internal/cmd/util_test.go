package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/service"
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

// workspace is a directory on the operating system's filesystem holding one book and a
// configuration file.
type workspace struct {
	book string
	cfg  string
}

// newWorkspace writes a book of one feature file and a configuration file under a
// temporary directory. Its repository is a local port nothing listens on: a scenario
// binds its steps against it, and one that calls it fails at once.
func newWorkspace(t *testing.T) workspace {
	t.Helper()
	cfg := writeConfig(t, specLocalRepository)
	dir := filepath.Dir(cfg)
	w := workspace{book: filepath.Join(dir, "smoke"), cfg: cfg}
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

var epoch = time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)

func epochPlus(d time.Duration) time.Time { return epoch.Add(d) }

// tableScenario is a planned scenario of the feature file path at line, in group when it is not
// empty, with one step per "<keyword> <text>".
func tableScenario(path string, line int64, name, group string, steps ...string) service.PlannedScenario {
	pickle := &messages.Pickle{Id: fmt.Sprintf("%s:%d", path, line), Name: name, Location: &messages.Location{Line: line}}
	planned := service.PlannedScenario{Group: group, Steps: len(steps), Keywords: make([]string, 0, len(steps))}
	for i, step := range steps {
		keyword, text, _ := strings.Cut(step, " ")
		planned.Keywords = append(planned.Keywords, keyword)
		pickle.Steps = append(pickle.Steps, &messages.PickleStep{Id: fmt.Sprintf("%s.%d", pickle.Id, i), Text: text})
	}
	planned.Scenario = service.Scenario{Source: service.Source{Path: path}, Pickle: pickle}
	return planned
}

// resultOf is the result of a run of planned, with results grouped by feature file in the order
// their files first come.
func resultOf(planned []service.PlannedScenario, results ...service.ScenarioResult) *service.ExecutionResult {
	r := &service.ExecutionResult{Planned: planned}
	index := map[string]int{}
	for _, res := range results {
		i, ok := index[res.Scenario.Source.Path]
		if !ok {
			i = len(r.Features)
			index[res.Scenario.Source.Path] = i
			r.Features = append(r.Features, service.FeatureResult{Source: res.Scenario.Source})
		}
		r.Features[i].Scenarios = append(r.Features[i].Scenarios, res)
	}
	return r
}

func evRunStarted(planned ...service.PlannedScenario) service.RunStarted {
	return service.RunStarted{RunID: "run-1", At: epoch, Scenarios: planned}
}

func evWaiting(p service.PlannedScenario, at time.Duration) service.ScenarioWaiting {
	return service.ScenarioWaiting{Scenario: p.Scenario, At: epochPlus(at)}
}

func evStarted(p service.PlannedScenario, at time.Duration) service.ScenarioStarted {
	return service.ScenarioStarted{Scenario: p.Scenario, TraceID: "trace-1", At: epochPlus(at)}
}

func evStepStarted(p service.PlannedScenario, index int, at time.Duration) service.StepStarted {
	return service.StepStarted{Scenario: p.Scenario, Index: index, At: epochPlus(at)}
}

func evStepFinished(p service.PlannedScenario, index int, status service.StepStatus, err error, at time.Duration) service.StepFinished {
	return service.StepFinished{Scenario: p.Scenario, Index: index, Status: status, Err: err, At: epochPlus(at)}
}

func evFinished(result service.ScenarioResult, at time.Duration) service.ScenarioFinished {
	return service.ScenarioFinished{Result: result, At: epochPlus(at)}
}

func evDraining(at time.Duration) service.RunDraining {
	return service.RunDraining{At: epochPlus(at)}
}

// tableOf folds the events into a progress table.
func tableOf(events ...service.Event) *progressTable {
	t := newProgressTable()
	for _, e := range events {
		t.apply(e)
	}
	return t
}
