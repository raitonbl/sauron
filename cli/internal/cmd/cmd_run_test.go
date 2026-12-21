package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

func TestRunRefusesItsFlags(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantMsg string
	}{
		{name: "no source", args: []string{"--name", "x"}, wantMsg: errRunWhich.Error()},
		{name: "two sources", args: []string{"--name", "x", "-p", "a", "--git", "https://h/r.git"}, wantMsg: errRunWhich.Error()},
		{name: "no name", args: []string{"-d", "a"}, wantMsg: `required flag(s) "name" not set`},
		{name: "a blank name", args: []string{"-d", "a", "--name", " "}, wantMsg: "--name is empty"},
		{name: "a ref without --git", args: []string{"-d", "a", "--name", "x", "--ref", "v1"}, wantMsg: "--ref and --path take --git"},
		{name: "a configuration file with -p", args: []string{"-p", "a", "--name", "x", "--config", "c.yaml"}, wantMsg: "--config and --engine take -d or --git"},
		{name: "a parameter with no value", args: []string{"-d", "a", "--name", "x", "--set", "version"}, wantMsg: `--set "version": name=value`},
		{name: "a selector key run does not take", args: []string{"-d", "a", "--name", "x", "-l", "status=failed"}, wantMsg: "status"},
		{name: "no concurrency", args: []string{"-d", "a", "--name", "x", "--max-concurrency", "0"}, wantMsg: "--max-concurrency must be at least 1"},
		{name: "credentials in the URI", args: []string{"--git", "https://me:s3cret@h/r.git", "--name", "x"}, wantMsg: "<uri>: credentials go in git's credential helper"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := newRunCmd(build, newOptions(nil))

			// Act
			r := executeWithErrOut(t, c, tt.args...)

			// Assert
			assert.ErrorContains(t, r.err, tt.wantMsg)
			assert.NotContains(t, r.err.Error(), "s3cret")
			assert.Equal(t, KindUsage, KindOf(r.err))
		})
	}
}

func TestRunADirectory(t *testing.T) {
	w := newWorkspace(t)
	tests := []struct {
		name      string
		args      []string
		report    bool
		want      []string
		wantFiles []string
		wantKind  Kind
	}{
		{
			name: "a failing scenario prints its group, its failure and the result, and keeps no report",
			args: []string{"-d", w.project},
			want: []string{
				"x: 1 scenario in 1 group\n", "NAME     MODE   STATUS", "<none>   pool   FAILED", "Deploy waits   <none>",
				"✗ FAILED    0 passed, 1 failed in ", "No report was kept: add --report <directory> to keep one.\n",
			},
			wantKind: KindFailed,
		},
		{
			name: "--report keeps the report there", args: []string{"-d", w.project}, report: true,
			wantFiles: []string{"overview.yaml", "smoke/deploy/Deploy-waits/scenario.yaml"}, wantKind: KindFailed,
		},
		{
			name: "-v prints each scenario as it ends", args: []string{"-d", w.project, "-v"},
			want: []string{"NAME           GROUP    STATUS   DURATION\n", "Deploy waits   <none>   FAILED   "}, wantKind: KindFailed,
		},
		{name: "-q prints nothing", args: []string{"-d", w.project, "-q"}, wantKind: KindFailed},
		{
			name: "--dry-run prints what would run, and runs nothing", args: []string{"-d", w.project, "--dry-run"},
			want: []string{"x: 1 scenario in 1 group\n", "<none>   pool   1\n", "Nothing was started: --dry-run.\n"},
		},
		{name: "-t that names no file refuses the run", args: []string{"-d", w.project, "-t", "nope.feature"}, wantKind: KindFailed, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			args := append([]string{"--config", w.cfg, "--name", "x"}, tt.args...)
			report := filepath.Join(t.TempDir(), "report")
			if tt.report {
				args = append(args, "--report", report)
			}

			// Act
			c := newRunCmd(build, newOptions(nil))
			c.SilenceUsage = true
			r := executeWithErrOut(t, c, args...)

			// Assert
			assertRunEnded(t, r, tt.wantKind, tt.want)
			if strings.Contains(tt.name, "-q") {
				assert.Empty(t, r.out)
			}
			for _, f := range tt.wantFiles {
				assert.FileExists(t, filepath.Join(report, filepath.FromSlash(f)))
			}
			if tt.report {
				assert.Contains(t, r.out, "Report: "+report+"\n")
			}
		})
	}
}

// KindUsage stands for no error: a run that passed.
func assertRunEnded(t *testing.T, r commandOutput, kind Kind, want []string) {
	t.Helper()
	if kind == KindUsage {
		require.NoError(t, r.err)
	} else {
		assert.Equal(t, kind, KindOf(r.err), "%v", r.err)
	}
	for _, w := range want {
		assert.Contains(t, r.out, w)
	}
}

// A web API with one project, "cli", whose execution "e1" runs a scenario in the group "release" and ends as end
// says; it records what it received.
type runAPI struct {
	url    string
	report string
	// The state of nightly, the finished execution a retry reads.
	oldState string
	mu       sync.Mutex
	received []string
}

func newRunAPI(t *testing.T, end, scenarioState string) *runAPI {
	t.Helper()
	a := &runAPI{report: t.TempDir(), oldState: "FAILED"}
	require.NoError(t, os.WriteFile(filepath.Join(a.report, "overview.yaml"), []byte("state: x\n"), 0o600))
	started, done := `"2026-12-21T10:00:00Z"`, `"2026-12-21T10:01:30Z"`
	execution := `{"id":"e1","name":"release-check","path":"/p","project":"cli","scenario":[],"maximumConcurrency":1,"tags":[],"reportDirectory":` +
		strconv.Quote(a.report) + `,"state":"` + end + `","creationDate":` + started + `,"startDate":` + started + `,"completionDate":` + done + `,"scenarioCount":{}}`
	scenarios := `[{"id":"s1","featureId":"f1","name":"Tag starts the release","line":3,"executionGroup":"release","state":"` + scenarioState +
		`","startDate":` + started + `,"completionDate":` + done + `,"stepCount":4,"finishedStepCount":4}]`
	scenario := strings.TrimSuffix(strings.TrimPrefix(scenarios, "["), "}]") + `,"step":[` +
		`{"index":0,"keyword":"Given","text":"a tag","state":"PASSED"},{"index":1,"keyword":"When","text":"the pipeline runs","state":"FAILED",` +
		`"error":"job \"test\" did not end as expected\nat line 9","expected":"FAILED","actual":"SUCCEEDED"},` +
		`{"index":2,"keyword":"Then","text":"it is released","state":"SKIPPED"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		a.mu.Lock()
		a.received = append(a.received, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(body)))
		a.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/info":
			_, _ = io.WriteString(w, `{"version":"2.0.0","home":"/h","maximumConcurrency":4,"repository":{},"engine":{}}`)
		case "POST /api/v1/validation":
			_, _ = io.WriteString(w, `{"state":"OK","feature":[{"path":"release.feature","numberOfScenarios":2,"selected":true,"scenario":[
				{"name":"Tag starts the release","line":3,"tags":["@sauron_group_release","@release"]},{"name":"Merge train","line":9,"tags":[]}]}]}`)
		case "POST /api/v1/execution":
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, strings.Replace(execution, `"`+end+`"`, `"STARTING"`, 1))
		case "GET /api/v1/execution/e1":
			_, _ = io.WriteString(w, execution)
		case "GET /api/v1/execution/e1/scenario":
			_, _ = io.WriteString(w, scenarios)
		case "GET /api/v1/execution/e1/scenario/s1":
			_, _ = io.WriteString(w, scenario)
		case "GET /api/v1/execution":
			_, _ = io.WriteString(w, `[{"id":"e0","name":"nightly","path":"/p","project":"cli","scenario":["release.feature","gone.feature:Gone"],`+
				`"parameters":{"version":"1","env":"staging"},"presetParameters":{"prod":{"env":"prod"}},"maximumConcurrency":3,"tags":[],`+
				`"reportDirectory":"/r","state":"`+a.oldState+`","creationDate":`+started+`,"scenarioCount":{}},`+
				`{"id":"e9","name":"nightly-retry-1","path":"/p","project":"cli","scenario":[],"maximumConcurrency":1,"tags":[],"reportDirectory":"/r","state":"COMPLETE","creationDate":`+started+`,"scenarioCount":{}}]`)
		case "GET /api/v1/execution/e0/feature":
			_, _ = io.WriteString(w, `[{"id":"f1","path":"release.feature","state":"FAILED","scenarioCount":{}}]`)
		case "GET /api/v1/execution/e0/scenario":
			_, _ = io.WriteString(w, `[{"id":"s1","featureId":"f1","name":"Tag starts the release","line":3,"state":"ERRORED","stepCount":4,"finishedStepCount":4},`+
				`{"id":"s2","featureId":"f1","name":"Merge train","line":9,"state":"PASSED","stepCount":4,"finishedStepCount":4}]`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"code":"NOT_FOUND","reason":"not found"}`)
		}
	}))
	t.Cleanup(srv.Close)
	a.url = srv.URL
	return a
}

func (a *runAPI) sent(prefix string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []string
	for _, r := range a.received {
		if strings.HasPrefix(r, prefix) {
			out = append(out, r)
		}
	}
	return out
}

func TestRunAProjectOnTheServer(t *testing.T) {
	tests := []struct {
		name         string
		end, state   string
		args         []string
		wantCreate   string
		want         []string
		wantKind     Kind
		wantNoReport bool
	}{
		{
			name: "it asks the server to run what -l selects, with its parameters and preset", end: "COMPLETE", state: "PASSED",
			args:       []string{"-l", "tag=release", "--set", "version=0.1.0", "--preset", "prod", "--max-concurrency", "2"},
			wantCreate: `POST /api/v1/execution {"name":"release-check","project":"cli","scenario":["release.feature:Tag starts the release"],"parameters":{"version":"0.1.0"},"preset":"prod","maximumConcurrency":2}`,
			want:       []string{"release-check: 1 scenario in 1 group\n", "release   queue   PASSED   1        0        1m30s\n", "✓ PASSED    1 passed in 1m30s\n"},
		},
		{
			name: "a failure prints the step that failed and why, and exits 1", end: "FAILED", state: "FAILED",
			wantCreate: `POST /api/v1/execution {"name":"release-check","project":"cli","maximumConcurrency":1}`,
			want: []string{"NAME                     GROUP     STEP   REASON\n",
				"Tag starts the release   release   2      job \"test\" did not end as expected (expected \"FAILED\", got \"SUCCEEDED\")\n", "✗ FAILED    0 passed, 1 failed in 1m30s\n"},
			wantKind:   KindFailed,
		},
		{name: "a cancelled execution exits 3", end: "STOPPED", state: "CANCELLED", wantKind: KindCancelled, want: []string{"⊘ CANCELLED    0 passed, 0 failed in 1m30s\n"}},
		{name: "--dry-run creates nothing", end: "COMPLETE", state: "PASSED", args: []string{"--dry-run"}, want: []string{"Nothing was started: --dry-run.\n"}, wantNoReport: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("SAURON_HOME", t.TempDir())
			api := newRunAPI(t, tt.end, tt.state)
			report := filepath.Join(t.TempDir(), "report")
			args := append([]string{"-p", "cli", "--name", "release-check", "--server", api.url, "--report", report}, tt.args...)

			// Act
			c := newRunCmd(build, newOptions(nil))
			c.SilenceUsage = true
			r := executeWithErrOut(t, c, args...)

			// Assert
			assertRunEnded(t, r, tt.wantKind, tt.want)
			assert.NotContains(t, r.errOut, "Error:", "the result line says how the execution ended")
			if tt.wantCreate != "" {
				assert.Equal(t, []string{tt.wantCreate}, api.sent("POST /api/v1/execution"))
			}
			if tt.wantNoReport {
				assert.Empty(t, api.sent("POST /api/v1/execution"))
				return
			}
			assert.FileExists(t, filepath.Join(report, "overview.yaml"))
			assert.True(t, strings.HasSuffix(r.out, "Report: "+report+"\n"), r.out)
		})
	}
}

func TestRunAProjectWithNoServerAndAHeldHome(t *testing.T) {
	// Arrange
	home := t.TempDir()
	t.Setenv("SAURON_HOME", home)
	require.NoError(t, os.WriteFile(filepath.Join(home, homeLockFile), []byte(strconv.Itoa(os.Getppid())+" serve\n"), 0o600))
	server := "http://127.0.0.1:" + strconv.Itoa(freePort(t))

	// Act
	r := executeWithErrOut(t, newRunCmd(build, newOptions(nil)), "-p", "cli", "--name", "x", "--server", server)

	// Assert
	assert.Equal(t, KindUnreachable, KindOf(r.err))
	assert.ErrorContains(t, r.err, "no Sauron answers at "+server+", and Sauron home is in use by `sauron serve` (pid "+strconv.Itoa(os.Getppid())+")")
}

func TestResolveSelection(t *testing.T) {
	all := candidatesOf(&executionusecase.ValidateResult{State: "OK", Feature: []executionusecase.ValidateFeature{
		{Path: "pipelines/release.feature", Selected: true, Scenario: []executionusecase.ValidateScenario{
			{Name: "Tag starts", Tags: []string{"@sauron_group_release", "@release"}}, {Name: "Notes", Tags: []string{"@docs"}},
		}},
		{Path: "approvals.feature", Selected: true, Scenario: []executionusecase.ValidateScenario{{Name: "Approve"}}},
		{Path: "skipped.feature", Selected: false, Scenario: []executionusecase.ValidateScenario{{Name: "Never"}}},
	}}, "")
	tests := []struct {
		name    string
		tests   testFilter
		labels  selector
		want    []string
		wantMsg string
	}{
		{name: "nothing narrows: every scenario, as none"},
		{name: "a folder", tests: testFilter{"pipelines/"}, want: []string{"pipelines/release.feature:Tag starts", "pipelines/release.feature:Notes"}},
		{name: "a scenario by name", tests: testFilter{"pipelines/release.feature:Notes"}, want: []string{"pipelines/release.feature:Notes"}},
		{name: "a tag, with or without @", labels: selector{"tag": "release"}, want: []string{"pipelines/release.feature:Tag starts"}},
		{name: "a group", labels: selector{"group": "release"}, want: []string{"pipelines/release.feature:Tag starts"}},
		{name: "a file that is not there", tests: testFilter{"pipelines/relase.feature"}, wantMsg: `-t "pipelines/relase.feature": no feature file of the project is there`},
		{name: "a scenario that is not there", tests: testFilter{"approvals.feature:Reject"}, wantMsg: `no scenario named "Reject" in approvals.feature`},
		{name: "a selection that keeps none", labels: selector{"tag": "nope"}, wantMsg: "no scenario of the project matches -t and -l"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := resolveSelection(all, tt.tests, tt.labels)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				assert.Equal(t, KindFailed, KindOf(err))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRunPrinterStopping(t *testing.T) {
	// Arrange
	var out strings.Builder
	p := newRunPrinter(&out, components.Style{}, false, nil)
	items := []client.Item[client.Scenario]{{Value: client.Scenario{State: "RUNNING"}}, {Value: client.Scenario{State: "PENDING"}}, {Value: client.Scenario{State: "PENDING"}}}

	// Act
	p.stopping(items)

	// Assert
	assert.Equal(t, "Stopping: 1 running scenario stopped, 2 did not start.\n", out.String())
}

func TestOutcomeError(t *testing.T) {
	tests := []struct {
		state model.ExecutionState
		want  Kind
	}{
		{state: model.ExecutionStateFailed, want: KindFailed},
		{state: model.ExecutionStateErrored, want: KindErrored},
		{state: model.ExecutionStateStopped, want: KindCancelled},
	}
	assert.NoError(t, outcomeError(model.ExecutionStateComplete))
	for _, tt := range tests {
		t.Run(string(tt.state), func(t *testing.T) {
			assert.Equal(t, tt.want, KindOf(outcomeError(tt.state)))
		})
	}
}
