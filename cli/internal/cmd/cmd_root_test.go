package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/cookiejar"
	neturl "net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap/zapcore"

	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		want       string
		wantParent string
	}{
		{name: "run is attached", args: []string{"run"}, want: "run", wantParent: "sauron"},
		{name: "validate is attached", args: []string{"validate"}, want: "validate", wantParent: "sauron"},
		{name: "show is attached", args: []string{"show"}, want: "show", wantParent: "sauron"},
		{name: "export is attached", args: []string{"export"}, want: "export", wantParent: "sauron"},
		{name: "show vocabulary is attached", args: []string{"show", "vocabulary"}, want: "vocabulary", wantParent: "show"},
		{name: "export vocabulary is attached", args: []string{"export", "vocabulary"}, want: "vocabulary", wantParent: "export"},
		{name: "version is attached", args: []string{"version"}, want: "version", wantParent: "sauron"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := New(build.Name, build.Version, build.Hash)

			// Act
			c, _, err := root.Find(tt.args)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, c.Name())
			assert.Equal(t, tt.wantParent, c.Parent().Name())
		})
	}
}

func TestNewHasNoVocabularyCommand(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "vocabulary", args: []string{"vocabulary"}},
		{name: "vocab", args: []string{"vocab"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := New(build.Name, build.Version, build.Hash)

			// Act
			c, _, err := root.Find(tt.args)

			// Assert
			assert.Same(t, root, c)
			assert.ErrorContains(t, err, `unknown command "`+tt.args[0]+`"`)
		})
	}
}

// feedOnOpen makes path a named pipe that gives content to reads readers in turn, and runs opened
// once the last one has opened it, so opened runs while that reader is reading. The function
// returned waits for the writer, first releasing it when nothing opened the pipe.
func feedOnOpen(t *testing.T, path, content string, reads int, opened func()) func() {
	t.Helper()
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	done := make(chan struct{})
	go func() {
		defer close(done)
		feedPipe(path, content, reads, opened)
	}()
	return func() {
		for range reads {
			select {
			case <-done:
				return
			default:
			}
			if r, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0); err == nil {
				_ = r.Close()
			}
		}
		<-done
	}
}

func feedPipe(path, content string, reads int, opened func()) {
	for i := range reads {
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		if i == reads-1 {
			opened()
		}
		_, _ = f.WriteString(content)
		_ = f.Close()
	}
}

// TestNewWithDrain runs a feature file that is a named pipe, read first by the validation and
// then by the run, and closes the drain once the run opens it to parse it: while the run's use
// case runs.
func TestNewWithDrain(t *testing.T) {
	tests := []struct {
		name         string
		opts         func(drain <-chan struct{}) []Option
		wantErrOut   []string
		wantNoErrOut []string
		wantOut      string
		// wantDrainings is how many DRAINING lines are written: one at most, whatever the heartbeat.
		wantDrainings int
	}{
		{
			name:          "the option's drain reaches the run, which skips its scenarios as drained",
			opts:          func(d <-chan struct{}) []Option { return []Option{WithDrain(d, nil)} },
			wantErrOut:    []string{"sauron: DRAINING", "SKIPPED"},
			wantNoErrOut:  []string{"FAILED"},
			wantOut:       "1 skipped",
			wantDrainings: 1,
		},
		{
			name:         "without the option the run never drains",
			opts:         func(<-chan struct{}) []Option { return nil },
			wantErrOut:   []string{"FAILED"},
			wantNoErrOut: []string{"DRAINING"},
			wantOut:      "1 failed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w := newWorkspace(t)
			feature := filepath.Join(t.TempDir(), "deploy.feature")
			drain := make(chan struct{})
			wait := feedOnOpen(t, feature, "Feature: x\n  Scenario: Deploy waits\n    Given the project \"group/x\"\n", 2, func() { close(drain) })
			root := New(build.Name, build.Version, build.Hash, tt.opts(drain)...)

			// Act
			r := executeWithErr(t, root, "run", "--config", w.cfg, feature, filepath.Join(t.TempDir(), "report"))
			wait()

			// Assert
			require.ErrorIs(t, r.err, errScenariosFailed)
			for _, want := range tt.wantErrOut {
				assert.Contains(t, r.errOut, want)
			}
			for _, no := range tt.wantNoErrOut {
				assert.NotContains(t, r.errOut, no)
			}
			assert.Equal(t, tt.wantDrainings, strings.Count(r.errOut, "sauron: DRAINING"))
			assert.Contains(t, r.out, tt.wantOut)
		})
	}
}

// TestNewWithDrainOutsideARun runs a command of the test's own, which closes the drain and
// waits for its ctx, an hour at most, in a bubble.
func TestNewWithDrainOutsideARun(t *testing.T) {
	tests := []struct {
		name    string
		opts    func(drain <-chan struct{}) []Option
		wantErr error
	}{
		{
			name:    "a drain closed outside a run cancels the command",
			opts:    func(d <-chan struct{}) []Option { return []Option{WithDrain(d, nil)} },
			wantErr: context.Canceled,
		},
		{
			name: "without the option nothing cancels the command",
			opts: func(<-chan struct{}) []Option { return nil },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				drain := make(chan struct{})
				root := New(build.Name, build.Version, build.Hash, tt.opts(drain)...)
				root.AddCommand(&cobra.Command{
					Use: "wait",
					RunE: func(c *cobra.Command, _ []string) error {
						close(drain)
						select {
						case <-c.Context().Done():
							return context.Cause(c.Context())
						case <-time.After(time.Hour):
							return nil
						}
					},
				})
				root.SetArgs([]string{"wait"})
				root.SetOut(io.Discard)
				root.SetErr(io.Discard)

				// Act
				err := root.ExecuteContext(t.Context())

				// Assert
				assert.Equal(t, tt.wantErr, err)
			})
		})
	}
}

// TestNewMasksSecrets fails each command that loads the configuration on a directory named
// after the configured token.
func TestNewMasksSecrets(t *testing.T) {
	const token = "s3cr3t-token"
	tests := []struct {
		name    string
		args    func(cfg, secretDir string) []string
		wantErr error
		wantMsg string
	}{
		{
			name: "run",
			args: func(cfg, secretDir string) []string {
				return []string{"run", "--config", cfg, secretDir + "/a.feature", secretDir + "/report"}
			},
			wantErr: fs.ErrNotExist,
			wantMsg: "validate: discovery: stat ***/a.feature: no such file or directory",
		},
		{
			name: "validate",
			args: func(cfg, secretDir string) []string {
				return []string{"validate", "--config", cfg, secretDir + "/a.feature"}
			},
			wantErr: fs.ErrNotExist,
			wantMsg: "validate: discovery: stat ***/a.feature: no such file or directory",
		},
		{
			name: "export vocabulary",
			args: func(cfg, secretDir string) []string {
				return []string{"export", "vocabulary", "--config", cfg, "--format", "json", secretDir + "/v.json"}
			},
			wantErr: fs.ErrNotExist,
			wantMsg: "write ***/v.json: open ***/v.json: no such file or directory",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("SAURON_REPOSITORY_TOKEN", token)
			cfg := writeConfig(t, specTokenless)
			t.Chdir(filepath.Dir(cfg))
			root := New(build.Name, build.Version, build.Hash)

			// Act
			r := executeWithErr(t, root, tt.args(filepath.Base(cfg), token)...)

			// Assert
			require.ErrorIs(t, r.err, tt.wantErr)
			assert.EqualError(t, r.err, tt.wantMsg)
			assert.Equal(t, "Error: "+tt.wantMsg+"\n", r.errOut)
		})
	}
}

func TestNewRootServes(t *testing.T) {
	// Arrange
	root := New(build.Name, build.Version, build.Hash)

	// Act
	runE := root.RunE

	// Assert
	assert.NotNil(t, runE)
}

func TestNewRootRefuses(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantMsg string
	}{
		{name: "--parameter is not a flag of the root", args: []string{"--parameter", "a=b"}, wantMsg: "unknown flag: --parameter"},
		{name: "a positional argument", args: []string{"extra"}, wantMsg: `unknown command "extra" for "sauron"`},
		{name: "the root's flags are not persistent", args: []string{"validate", "--repository-url", "x"}, wantMsg: "unknown flag: --repository-url"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := New(build.Name, build.Version, build.Hash)

			// Act
			_, err := execute(t, root, tt.args...)

			// Assert
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

func TestNewRootFlagsStayOnTheRoot(t *testing.T) {
	// Arrange
	root := New(build.Name, build.Version, build.Hash)

	// Act
	out, err := execute(t, root, "run", "--help")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(out, "--repository-url"))
}

func TestServerConfig(t *testing.T) {
	const (
		specOneEngine = `spec:
  repository:
    kind: gitlab
    url: https://gitlab.local
    token: t
  engines:
    ci:
      $ref: repository
`
		specNoDefault = `spec:
  repository:
    kind: gitlab
    url: https://gitlab.local
    token: t
  engines:
    ci:
      $ref: repository
    argo:
      kind: argo-workflows
      url: https://argo.local
      namespace: ci
      refParameter: git-ref
`
		specNoEngine = `spec:
  repository:
    kind: gitlab
    url: https://gitlab.local
    token: t
`
	)
	tests := []struct {
		name       string
		spec       string
		flags      configFlags
		wantEngine string
		wantURL    string
		wantToken  string
		wantMsgs   []string
	}{
		{name: "the environment's parameters are ignored", spec: specLocalRepository, wantEngine: "ci", wantURL: "http://127.0.0.1:1", wantToken: "unused"},
		{name: "a single engine is selected without default", spec: specOneEngine, wantEngine: "ci", wantURL: "https://gitlab.local", wantToken: "t"},
		{name: "two engines and none default", spec: specNoDefault, wantMsgs: []string{"argo, ci are configured and none is default"}},
		{name: "no engine", spec: specNoEngine, wantMsgs: []string{"engine: none is configured"}},
		{name: "a repository without a token", spec: specTokenless, wantMsgs: []string{"repository.token"}},
		{
			name:       "the flags are applied",
			spec:       specTwoEngines,
			flags:      configFlags{set: []string{"repository.url=https://other.local"}, repositoryToken: "flag-token", engine: "argo"},
			wantEngine: "argo",
			wantURL:    "https://other.local",
			wantToken:  "flag-token",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(build.EnvPrefix()+"_REPOSITORY_TOKEN", "")
			t.Setenv(build.EnvPrefix()+"_PARAMETER_VERSION", "1")
			flags := tt.flags
			flags.file = writeConfig(t, tt.spec)

			// Act
			cfg, err := serverConfig(build, flags)

			// Assert
			if tt.wantMsgs != nil {
				for _, msg := range tt.wantMsgs {
					assert.ErrorContains(t, err, msg)
				}
				return
			}
			require.NoError(t, err)
			assert.Empty(t, cfg.Parameters)
			assert.Equal(t, tt.wantEngine, cfg.EngineName)
			assert.Equal(t, tt.wantURL, cfg.Repository.URL)
			assert.Equal(t, tt.wantToken, cfg.Repository.Token)
		})
	}
}

func TestServeWith(t *testing.T) {
	const url = "http://127.0.0.1:4242/?token=tok"
	live := mock.MatchedBy(func(ctx context.Context) bool { return ctx.Err() == nil })
	ended := mock.MatchedBy(func(ctx context.Context) bool { return ctx.Err() != nil })
	neverStopped := func(*servicemock.MockBasedExecutionService) {}
	stopsWith := func(err error) func(*servicemock.MockBasedExecutionService) {
		return func(m *servicemock.MockBasedExecutionService) { m.On("Stop", live).Return(err).Once() }
	}
	stopsEnded := func(m *servicemock.MockBasedExecutionService) {
		m.On("Stop", ended).Return(errors.New("wait for execution X: context canceled")).Once()
	}
	waitsForCtx := func(m *servicemock.MockBasedExecutionService) {
		m.On("Stop", live).Run(func(args mock.Arguments) { <-args.Get(0).(context.Context).Done() }).Return(context.Canceled).Once()
	}
	newStop := func() chan struct{} { return make(chan struct{}) }
	noStop := func() chan struct{} { return nil }
	tests := []struct {
		name     string
		writeErr error
		newStop  func() chan struct{}
		setup    func(*servicemock.MockBasedExecutionService)
		signal   func(stop chan struct{}, cancel context.CancelFunc)
		wantErr  error
		wantMsg  string
	}{
		{
			name:    "a first Ctrl+C stops the executions with the live ctx",
			newStop: newStop,
			setup:   stopsWith(nil),
			signal:  func(stop chan struct{}, _ context.CancelFunc) { close(stop) },
		},
		{
			name:    "a second Ctrl+C ends the wait for the executions",
			newStop: newStop,
			setup:   waitsForCtx,
			signal: func(stop chan struct{}, cancel context.CancelFunc) {
				close(stop)
				synctest.Wait()
				cancel()
			},
			wantErr: context.Canceled,
			wantMsg: "shut down: context canceled",
		},
		{
			// The signal handler closes the same channel for a SIGTERM while the server runs.
			name:    "a SIGTERM turned into a drain stops like a first Ctrl+C",
			newStop: newStop,
			setup:   stopsWith(nil),
			signal:  func(stop chan struct{}, _ context.CancelFunc) { close(stop) },
		},
		{
			name:    "a ctx that ends with no stop stops the executions with the ended ctx",
			newStop: newStop,
			setup:   stopsEnded,
			signal:  func(_ chan struct{}, cancel context.CancelFunc) { cancel() },
			wantErr: context.Canceled,
			wantMsg: "serve: context canceled",
		},
		{
			name:    "no drain given stops the executions once the ctx ends",
			newStop: noStop,
			setup:   stopsEnded,
			signal:  func(_ chan struct{}, cancel context.CancelFunc) { cancel() },
			wantErr: context.Canceled,
			wantMsg: "serve: context canceled",
		},
		{
			name:    "a failed shutdown is returned",
			newStop: newStop,
			setup:   stopsWith(errBoom),
			signal:  func(stop chan struct{}, _ context.CancelFunc) { close(stop) },
			wantErr: errBoom,
			wantMsg: "shut down: boom",
		},
		{
			name:     "the URL cannot be printed",
			writeErr: errWrite,
			newStop:  newStop,
			setup:    neverStopped,
			signal:   func(chan struct{}, context.CancelFunc) {},
			wantErr:  errWrite,
			wantMsg:  "print address: broken pipe",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				out, written := newWriter(t, tt.writeErr)
				stop := tt.newStop()
				executions := &servicemock.MockBasedExecutionService{}
				tt.setup(executions)
				done := make(chan error, 1)
				go func() { done <- serveWith(ctx, out, url, stop, executions) }()
				synctest.Wait()
				printed := written.String()

				// Act
				tt.signal(stop, cancel)
				err := <-done

				// Assert
				assert.Equal(t, url+"\n", printed)
				executions.AssertExpectations(t)
				if tt.wantMsg != "" {
					assert.ErrorIs(t, err, tt.wantErr)
					assert.EqualError(t, err, tt.wantMsg)
					return
				}
				assert.NoError(t, err)
			})
		})
	}
}

// liveServer is a server started by startServing: its printed URL, its address and the end of
// the function that runs it.
type liveServer struct {
	url, base, token string
	done             chan error
}

// startServing runs serve with out a pipe, in a goroutine, and returns once it printed the URL.
func startServing(t *testing.T, serve func(out io.Writer) error) liveServer {
	t.Helper()
	r, w := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := serve(w)
		_ = w.Close()
		done <- err
	}()
	line, err := bufio.NewReader(r).ReadString('\n')
	require.NoError(t, err)
	go func() { _, _ = io.Copy(io.Discard, r) }()
	u, err := neturl.Parse(strings.TrimSuffix(line, "\n"))
	require.NoError(t, err)
	return liveServer{url: u.String(), base: "http://" + u.Host, token: u.Query().Get("token"), done: done}
}

func newClient(t *testing.T, withJar bool) *http.Client {
	t.Helper()
	c := &http.Client{Timeout: 10 * time.Second}
	if withJar {
		jar, err := cookiejar.New(nil)
		require.NoError(t, err)
		c.Jar = jar
	}
	return c
}

func get(t *testing.T, c *http.Client, url string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	require.NoError(t, err)
	resp, err := c.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(body)
}

// TestServe runs the root command on the real graph and a real socket.
func TestServe(t *testing.T) {
	// Arrange
	t.Setenv("SAURON_LOG_LEVEL", "error")
	cfg := writeConfig(t, specLocalRepository)
	stop := make(chan struct{})
	var termDrains atomic.Bool
	root := New(build.Name, build.Version, build.Hash, WithDrain(stop, &termDrains))
	root.SetErr(io.Discard)
	root.SetArgs([]string{"--config", cfg})
	srv := startServing(t, func(out io.Writer) error {
		root.SetOut(out)
		return root.ExecuteContext(t.Context())
	})
	withJar := newClient(t, true)

	// Act
	pageStatus, _ := get(t, withJar, srv.url)
	infoStatus, infoBody := get(t, withJar, srv.base+"/api/v1/info")
	anonymousStatus, _ := get(t, newClient(t, false), srv.base+"/api/v1/info")
	drainsWhileServing := termDrains.Load()

	// Assert
	assert.Equal(t, http.StatusOK, pageStatus)
	assert.Equal(t, http.StatusOK, infoStatus)
	var info struct {
		Engine             struct{ Name string } `json:"engine"`
		MaximumConcurrency int                   `json:"maximumConcurrency"`
	}
	require.NoError(t, json.Unmarshal([]byte(infoBody), &info))
	assert.Equal(t, "ci", info.Engine.Name)
	assert.Equal(t, runtime.GOMAXPROCS(0), info.MaximumConcurrency)
	assert.Equal(t, http.StatusUnauthorized, anonymousStatus)
	assert.True(t, drainsWhileServing, "a SIGTERM drains while the server runs")
	t.Run("a first interrupt stops cleanly instead of cancelling", func(t *testing.T) {
		// Act
		close(stop)
		err := <-srv.done

		// Assert
		require.NoError(t, err)
		_, dialErr := net.Dial("tcp", strings.TrimPrefix(srv.base, "http://"))
		assert.Error(t, dialErr, "the port refuses connections")
		assert.False(t, termDrains.Load(), "a SIGTERM cancels again once the server stopped")
	})
}

func TestNewTermDrainsOnlyWhileServing(t *testing.T) {
	tests := []struct {
		name string
		args func(cfg, dir string) []string
	}{
		{name: "run", args: func(cfg, dir string) []string {
			return []string{"run", "--config", cfg, filepath.Join(dir, "absent.feature"), filepath.Join(dir, "report")}
		}},
		{name: "validate", args: func(cfg, dir string) []string {
			return []string{"validate", "--config", cfg, filepath.Join(dir, "absent.feature")}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := writeConfig(t, specLocalRepository)
			var termDrains atomic.Bool
			root := New(build.Name, build.Version, build.Hash, WithDrain(make(chan struct{}), &termDrains))

			// Act
			_, err := execute(t, root, tt.args(cfg, t.TempDir())...)

			// Assert
			require.Error(t, err)
			assert.False(t, termDrains.Load())
		})
	}
}

// TestServeHidesTheRepositoryToken reads every view of the configuration from the real graph and
// keeps its error output, the request log included.
func TestServeHidesTheRepositoryToken(t *testing.T) {
	// Arrange
	const repositoryToken = "tok-9f3a-unique"
	t.Setenv("SAURON_LOG_LEVEL", "debug")
	cfg, err := serverConfig(build, configFlags{file: writeConfig(t, strings.Replace(specLocalRepository, "token: unused", "token: "+repositoryToken, 1))})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var errOut lockedBuffer
	srv := startServing(t, func(out io.Writer) error {
		return serve(ctx, out, build, cfg, nil, fx.Decorate(func() zapcore.WriteSyncer { return zapcore.AddSync(&errOut) }))
	})
	client := newClient(t, true)
	get(t, client, srv.url)
	bodies := map[string]string{}

	// Act
	for _, path := range []string{"/api/v1/configuration", "/api/v1/plugin", "/api/v1/info", "/api/v1/vocabulary"} {
		status, body := get(t, client, srv.base+path)
		require.Equal(t, http.StatusOK, status, path)
		bodies[path] = body
	}
	cancel()
	<-srv.done

	// Assert
	for path, body := range bodies {
		assert.NotContains(t, body, repositoryToken, path)
	}
	var entries []map[string]any
	require.NoError(t, json.Unmarshal([]byte(bodies["/api/v1/configuration"]), &entries))
	assert.Contains(t, entries, map[string]any{"key": "repository.token", "sensitive": true})
	log := errOut.String()
	assert.Contains(t, log, "/api/v1/info", "the request log is on")
	assert.NotContains(t, log, srv.token)
	assert.NotContains(t, log, repositoryToken)
}
