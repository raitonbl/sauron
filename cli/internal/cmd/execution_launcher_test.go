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
	"github.com/raitonbl/sauron/cli/internal/service"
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
	global, scenarios, plugins, suites pond.Pool
}

func newServerPools(t *testing.T) serverPools {
	t.Helper()
	global := pond.NewPool(0, pond.WithoutPanicRecovery())
	t.Cleanup(global.StopAndWait)
	return serverPools{global: global, scenarios: global.NewSubpool(2), plugins: global.NewSubpool(2), suites: global.NewSubpool(0)}
}

func (p serverPools) all() []pond.Pool {
	return []pond.Pool{p.global, p.scenarios, p.plugins, p.suites}
}

func launcherOf(pools serverPools, stderr zapcore.WriteSyncer) service.RunnerFactory {
	return newRunnerFactory(struct {
		fx.In
		Build     config.BuildInfo
		Global    pond.Pool `name:"global"`
		Scenarios pond.Pool `name:"scenarios"`
		Plugins   pond.Pool `name:"plugins"`
		Suites    pond.Pool `name:"suites"`
		Stderr    zapcore.WriteSyncer
	}{Build: build, Global: pools.global, Scenarios: pools.scenarios, Plugins: pools.plugins, Suites: pools.suites, Stderr: stderr})
}

func plan(t *testing.T) service.ExecutionPlan {
	dir := t.TempDir()
	return service.ExecutionPlan{ID: "01JDZ8AAAAAAAAAAAAAAAAAAAA", Path: filepath.Join(dir, "collection"), ReportDir: filepath.Join(dir, "report")}
}

func TestRunnerFactoryReturnsTheGraphError(t *testing.T) {
	// Arrange
	pools := newServerPools(t)
	launch := launcherOf(pools, zapcore.Lock(zapcore.AddSync(&bytes.Buffer{})))

	// Act
	result, err := launch(t.Context(), failingConfiguration("error"), plan(t))

	// Assert
	assert.Nil(t, result)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "s3cr3t")
}

func TestRunnerFactoryLeavesTheServerPoolsRunning(t *testing.T) {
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
	launch := launcherOf(pools, zapcore.Lock(zapcore.AddSync(&bytes.Buffer{})))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := launch(tt.context(t), failingConfiguration("error"), plan(t))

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

func TestRunnerFactoryLogsWithTheExecutionID(t *testing.T) {
	// Arrange
	pools := newServerPools(t)
	var written bytes.Buffer
	p := plan(t)
	launch := launcherOf(pools, zapcore.Lock(zapcore.AddSync(&written)))

	// Act
	_, err := launch(t.Context(), failingConfiguration("debug"), p)

	// Assert
	require.Error(t, err)
	require.NotEmpty(t, written.String())
	for line := range strings.Lines(written.String()) {
		var fields map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &fields), line)
		assert.Equal(t, p.ID, fields["execution.id"], line)
	}
}

func TestRunnerFactoryWrapsTheRunError(t *testing.T) {
	// Arrange
	pools := newServerPools(t)
	launch := launcherOf(pools, zapcore.Lock(zapcore.AddSync(&bytes.Buffer{})))
	cfg := config.Configuration{Repository: config.Repository{Kind: config.KindGitHub, Token: "s3cr3t"}, Log: config.Log{Level: "error"}}

	// Act
	result, err := launch(t.Context(), cfg, plan(t))

	// Assert
	assert.Nil(t, result)
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "run: execution: "), err.Error())
	assert.True(t, errors.Is(err, fs.ErrNotExist), err.Error())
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

// TestServerNoSecretReachesTheAPI runs an execution on the graph serve builds, the command's runner factory included,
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
