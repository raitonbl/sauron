package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration/builtin/process"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// failingConfiguration is refused by the run's graph: its repository has an unknown kind.
func failingConfiguration(level string) config.Configuration {
	return config.Configuration{
		Repository: config.Repository{Kind: "unknown", URL: "https://repository.local", Token: "s3cr3t"},
		Log:        config.Log{Level: level},
	}
}

// serverPools is the pool tree of the server, which every execution's graph shares.
type serverPools struct {
	appPondPool, scenarioPondPool, pluginPondPool, suitePondPool pond.Pool
}

func newServerPools(t *testing.T) serverPools {
	t.Helper()
	appPondPool := pond.NewPool(0, pond.WithoutPanicRecovery())
	t.Cleanup(appPondPool.StopAndWait)
	return serverPools{appPondPool: appPondPool, scenarioPondPool: appPondPool.NewSubpool(2), pluginPondPool: appPondPool.NewSubpool(2), suitePondPool: appPondPool.NewSubpool(0)}
}

func (p serverPools) all() []pond.Pool {
	return []pond.Pool{p.appPondPool, p.scenarioPondPool, p.pluginPondPool, p.suitePondPool}
}

func runnerOf(pools serverPools, stderr zapcore.WriteSyncer, cfg config.Configuration) *executionRunner {
	return &executionRunner{
		build: build, cfg: cfg, stderr: stderr, groups: new(process.Groups),
		appPondPool: pools.appPondPool, scenarioPondPool: pools.scenarioPondPool, pluginPondPool: pools.pluginPondPool, suitePondPool: pools.suitePondPool,
	}
}

func plan(t *testing.T) service.RunPlan {
	dir := t.TempDir()
	return service.RunPlan{ID: "01JDZ8AAAAAAAAAAAAAAAAAAAA", Path: filepath.Join(dir, "collection"), ReportDirectory: filepath.Join(dir, "report"), Events: event.New[service.Event]()}
}

func TestNewExecutionRunnerSharesTheGroups(t *testing.T) {
	// Arrange
	groups := new(process.Groups)
	var runner service.Runner

	// Act
	err := fx.New(fx.NopLogger, baseGraph(config.Configuration{}, fx.Supply(build, groups)), fx.Provide(newExecutionRunner), fx.Populate(&runner)).Err()

	// Assert
	require.NoError(t, err)
	require.IsType(t, &executionRunner{}, runner)
	assert.Same(t, groups, runner.(*executionRunner).groups)
}

func TestExecutionRunnerReturnsTheGraphError(t *testing.T) {
	// Arrange
	pools := newServerPools(t)
	runner := runnerOf(pools, zapcore.Lock(zapcore.AddSync(&bytes.Buffer{})), failingConfiguration("error"))

	// Act
	err := runner.Run(t.Context(), plan(t))

	// Assert
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "s3cr3t")
}

func TestExecutionRunnerLeavesTheServerPoolsRunning(t *testing.T) {
	tests := []struct {
		name    string
		context func(t *testing.T) context.Context
	}{
		{name: "failing", context: func(t *testing.T) context.Context { return t.Context() }},
		{name: "cancelled before start", context: func(t *testing.T) context.Context {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			return ctx
		}},
	}
	// Arrange
	pools := newServerPools(t)
	runner := runnerOf(pools, zapcore.Lock(zapcore.AddSync(&bytes.Buffer{})), failingConfiguration("error"))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := runner.Run(tt.context(t), plan(t))

			// Assert
			require.Error(t, err)
			for _, p := range pools.all() {
				assert.False(t, p.Stopped())
				ran := false
				require.NoError(t, p.Submit(func() { ran = true }).Wait())
				assert.True(t, ran)
			}
		})
	}
}

func TestExecutionRunnerLogsWithTheExecutionID(t *testing.T) {
	// Arrange
	pools := newServerPools(t)
	var written bytes.Buffer
	p := plan(t)
	runner := runnerOf(pools, zapcore.Lock(zapcore.AddSync(&written)), failingConfiguration("debug"))

	// Act
	err := runner.Run(t.Context(), p)

	// Assert
	require.Error(t, err)
	require.NotEmpty(t, written.String())
	for line := range strings.Lines(written.String()) {
		var fields map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &fields), line)
		assert.Equal(t, p.ID, fields["execution.id"], line)
	}
}

func TestExecutionRunnerWrapsTheRunError(t *testing.T) {
	// Arrange
	pools := newServerPools(t)
	cfg := config.Configuration{Repository: config.Repository{Kind: config.KindGitHub, Token: "s3cr3t"}, Log: config.Log{Level: "error"}}
	runner := runnerOf(pools, zapcore.Lock(zapcore.AddSync(&bytes.Buffer{})), cfg)

	// Act
	err := runner.Run(t.Context(), plan(t))

	// Assert
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "run: execution: "), err.Error())
	assert.True(t, errors.Is(err, fs.ErrNotExist), err.Error())
}

// TestExecutionRunnerRunsUnderThePlan runs on a server configuration whose parameters the plan's replace, and on
// a scenarios pool of 2 workers.
func TestExecutionRunnerRunsUnderThePlan(t *testing.T) {
	tests := []struct {
		name   string
		plan   func(collection, reportDir string) service.RunPlan
		assert func(t *testing.T, reportDir string, err error)
	}{
		{
			name: "the plan's concurrency, not the server's",
			plan: func(collection, _ string) service.RunPlan {
				return service.RunPlan{Path: collection, MaximumConcurrency: 3, Events: event.New[service.Event]()}
			},
			assert: func(t *testing.T, _ string, err error) {
				assert.ErrorContains(t, err, "concurrency 3: at most 2")
			},
		},
		{
			name: "the plan's parameters replace the server's",
			plan: func(collection, reportDir string) service.RunPlan {
				return service.RunPlan{Path: collection, ReportDirectory: reportDir, Parameters: map[string]string{"env": "prod"}, MaximumConcurrency: 1, Events: event.New[service.Event]()}
			},
			assert: func(t *testing.T, reportDir string, _ error) {
				overview, err := os.ReadFile(filepath.Join(reportDir, "overview.yaml"))
				require.NoError(t, err)
				assert.Contains(t, string(overview), "env: prod")
				assert.NotContains(t, string(overview), "leak")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{
				Repository:  config.Repository{Kind: config.KindGitHub, Token: "s3cr3t"},
				Log:         config.Log{Level: "error"},
				Parameters:  map[string]string{"leak": "x"},
				Concurrency: 2,
			}
			dir := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: y\n    Given no sentence matches this step\n"})
			reportDir := filepath.Join(dir, "report")
			runner := runnerOf(newServerPools(t), zapcore.Lock(zapcore.AddSync(&bytes.Buffer{})), cfg)

			// Act
			err := runner.Run(t.Context(), tt.plan(filepath.Join(dir, "smoke"), reportDir))

			// Assert
			tt.assert(t, reportDir, err)
		})
	}
}

// sseFrames reads the stream's frames, each "id/event/data" block whole, until the frame telling the execution
// finished. A keep-alive comment is no frame.
func sseFrames(t *testing.T, body io.Reader) []string {
	t.Helper()
	var frames []string
	var frame, data string
	r := bufio.NewReader(body)
	for {
		line, err := r.ReadString('\n')
		require.NoError(t, err, "the stream ended before the execution finished")
		if line != "\n" {
			frame += line
			if rest, ok := strings.CutPrefix(line, "data: "); ok {
				data = rest
			}
			continue
		}
		if data == "" {
			frame = ""
			continue
		}
		frames = append(frames, frame)
		var env struct {
			EventType string `json:"eventType"`
			Event     struct {
				Execution struct {
					State service.State `json:"state"`
				} `json:"execution"`
			} `json:"event"`
		}
		require.NoError(t, json.Unmarshal([]byte(data), &env))
		frame, data = "", ""
		if env.EventType == "ExecutionStateChangeEvent" && env.Event.Execution.State.Finished() {
			return frames
		}
	}
}

// openStream subscribes to the event stream at query, after lastEventID when not empty.
func openStream(ctx context.Context, t *testing.T, c *http.Client, url, lastEventID string) io.ReadCloser {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	require.NoError(t, err)
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	resp, err := c.Do(req)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp.Body
}

// TestServerNoSecretReachesTheAPI runs an execution on the graph serve builds, the command's execution runner included,
// whose failure carries the repository token, and reads it back through every view of the API: the token is in no
// JSON body and no event frame, and the masked marker is where the error is.
func TestServerNoSecretReachesTheAPI(t *testing.T) {
	const token = "tok-7c1e-unique"
	tests := []struct {
		name string
		// arrange returns the configuration's repository URL; it may put the token in the run's environment.
		arrange            func(t *testing.T, dir string) string
		wantMasked         string
		wantExecutionError string
	}{
		{
			name:               "a step fails calling a repository whose URL holds the token",
			arrange:            func(*testing.T, string) string { return "http://127.0.0.1:1/" + token },
			wantMasked:         `Get \"http://127.0.0.1:1/***/api/v4/projects/group%2Fx\"`,
			wantExecutionError: `^$`,
		},
		{
			name: "the run fails on a temporary folder whose path holds the token",
			arrange: func(t *testing.T, dir string) string {
				t.Setenv("TMPDIR", filepath.Join(dir, "missing-"+token))
				return "http://127.0.0.1:1"
			},
			wantMasked:         `/missing-***`,
			wantExecutionError: `^run: execution: run dir: .*/missing-\*\*\*`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("SAURON_LOG_LEVEL", "error")
			dir := t.TempDir()
			collection := filepath.Join(dir, "smoke")
			require.NoError(t, os.MkdirAll(collection, 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(collection, "deploy.feature"), []byte("Feature: x\n  Scenario: Deploy waits\n    Given the project \"group/x\"\n"), 0o600))
			spec := strings.NewReplacer("token: unused", "token: "+token, "http://127.0.0.1:1", tt.arrange(t, dir)).Replace(specLocalRepository)
			cfg, err := serverConfig(build, configFlags{file: writeConfig(t, spec)})
			require.NoError(t, err)
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			srv := startServing(t, func(out io.Writer) error { return serve(ctx, out, build, cfg, nil) })
			client := newClient(t, true)
			get(t, client, srv.url)
			streaming := &http.Client{Jar: client.Jar}
			overview := bufio.NewReader(openStream(ctx, t, streaming, srv.base+"/api/v1/event", ""))
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.base+"/api/v1/execution",
				strings.NewReader(fmt.Sprintf(`{"name":"Release check","path":%q,"reportDirectory":%q}`, collection, filepath.Join(dir, "out"))))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")

			// Act
			resp, err := client.Do(req)
			require.NoError(t, err)
			createdBody, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			_ = resp.Body.Close()
			require.Equal(t, http.StatusCreated, resp.StatusCode, string(createdBody))
			href := resp.Header.Get("Location")
			id := href[strings.LastIndex(href, "/")+1:]
			overviewFrames := sseFrames(t, overview)
			createEventID := strings.TrimPrefix(strings.SplitN(overviewFrames[0], "\n", 2)[0], "id: ")
			executionFrames := sseFrames(t, openStream(ctx, t, streaming, srv.base+"/api/v1/event?executionId="+id, createEventID))
			bodies := []string{string(createdBody)}
			_, executionBody := get(t, client, srv.base+href)
			_, scenariosBody := get(t, client, srv.base+href+"/scenario")
			bodies = append(bodies, executionBody, scenariosBody)
			var scenarios []struct {
				Href string `json:"href"`
			}
			require.NoError(t, json.Unmarshal([]byte(scenariosBody), &scenarios))
			for _, sc := range scenarios {
				for _, read := range []string{"", "/log", "/trace"} {
					status, body := get(t, client, srv.base+sc.Href+read)
					require.Equal(t, http.StatusOK, status, sc.Href+read)
					bodies = append(bodies, body)
				}
			}
			cancel()
			<-srv.done

			// Assert
			var execution struct {
				Error string `json:"error"`
			}
			require.NoError(t, json.Unmarshal([]byte(executionBody), &execution))
			assert.Regexp(t, tt.wantExecutionError, execution.Error)
			all := strings.Join(append(append(bodies, overviewFrames...), executionFrames...), "\n")
			assert.NotContains(t, all, token)
			assert.Contains(t, all, tt.wantMasked)
		})
	}
}

// TestExecutionRunnerTraces pins that each execution is executed with tracing: its spans reach the run's traces.jsonl.
func TestExecutionRunnerTraces(t *testing.T) {
	// Arrange
	cfg := config.Configuration{Repository: config.Repository{Kind: config.KindGitHub, Token: "s3cr3t"}, Log: config.Log{Level: "error"}}
	dir := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: y\n    Given no sentence matches this step\n"})
	reportDir := filepath.Join(dir, "report")
	runner := runnerOf(newServerPools(t), zapcore.Lock(zapcore.AddSync(&bytes.Buffer{})), cfg)

	// Act
	err := runner.Run(t.Context(), service.RunPlan{Path: filepath.Join(dir, "smoke"), ReportDirectory: reportDir, MaximumConcurrency: 1, Events: event.New[service.Event]()})

	// Assert
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(reportDir, "traces.jsonl"))
}
