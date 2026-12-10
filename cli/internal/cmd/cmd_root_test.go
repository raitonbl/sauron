package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/cookiejar"
	neturl "net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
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
		{name: "export commands is attached", args: []string{"export", "commands"}, want: "commands", wantParent: "export"},
		{name: "export configuration is attached", args: []string{"export", "configuration"}, want: "configuration", wantParent: "export"},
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

// Makes path a named pipe that gives content to reads readers in turn, and runs opened once the last one has its
// content, so opened runs while that reader waits for the end. The function returned waits for the feeder, first
// standing in as a reader when nothing read the pipe.
func feedOnOpen(t *testing.T, path, content string, reads int, opened func()) func() {
	t.Helper()
	w, err := newPipe(path)
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		feedPipe(w, path, content, reads, opened)
	}()
	return func() {
		for {
			fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
			finished := false
			select {
			case <-done:
				finished = true
			case <-time.After(10 * time.Millisecond):
			}
			if err == nil {
				_ = syscall.Close(fd)
			}
			if finished {
				return
			}
		}
	}
}

// The parser opens a pipe without waiting for a writer and reads one that has none as empty, so a writer holds every
// pipe before it is at path, and writes once a reader opened it: before, the write fails. A reader that has its content
// still holds the pipe until it sees the end, so the next pipe replaces path before the writer closes.
func feedPipe(w *os.File, path, content string, reads int, opened func()) {
	for i := 0; ; i++ {
		if err := writeOnceRead(w, content); err != nil {
			break
		}
		if i == reads-1 {
			opened()
			break
		}
		next, err := newPipe(path)
		if err != nil {
			break
		}
		_ = w.Close()
		w = next
	}
	_ = w.Close()
}

func writeOnceRead(w *os.File, content string) error {
	for {
		_, err := w.WriteString(content)
		if !errors.Is(err, syscall.EPIPE) {
			return err
		}
		time.Sleep(time.Millisecond)
	}
}

// A writer's open waits for a reader, so a reader opens the pipe for it and leaves.
func newPipe(path string) (*os.File, error) {
	next := path + ".next"
	if err := syscall.Mkfifo(next, 0o600); err != nil {
		return nil, err
	}
	r, err := os.OpenFile(next, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	w, err := os.OpenFile(next, os.O_WRONLY, 0)
	_ = r.Close()
	if err != nil {
		return nil, err
	}
	if err := os.Rename(next, path); err != nil {
		_ = w.Close()
		return nil, err
	}
	return w, nil
}

// Signals forwarded once the run use case has passed the drain on to the execution.
type drainForwardSignal struct {
	service.ExecutionService
	forwarded func()
}

func (d drainForwardSignal) Drain(id string) error {
	defer d.forwarded()
	return d.ExecutionService.Drain(id)
}

// The feature file is a named pipe, read by the validation and then by the run: the drain closes
// once the run opens it, so while the run use case executes, which is when the state is read. The run
// reads on only once the drain reached the execution, which another goroutine passes it on to.
func TestNewWithDrain(t *testing.T) {
	tests := []struct {
		name              string
		opts              func(drain <-chan struct{}, state *ProcessState) []Option
		wantErrOut        []string
		wantNoErrOut      []string
		wantOut           string
		wantDrainingLines int
		wantDuring        Activity
	}{
		{
			name:              "the option's drain reaches the run, which is Running and cancels its scenarios as drained",
			opts:              func(d <-chan struct{}, s *ProcessState) []Option { return []Option{WithDrain(d, s)} },
			wantErrOut:        []string{"sauron: DRAINING", "CANCELLED"},
			wantNoErrOut:      []string{"FAILED"},
			wantOut:           "1 cancelled",
			wantDrainingLines: 1,
			wantDuring:        Running,
		},
		{
			name:         "without the option the run never drains",
			opts:         func(<-chan struct{}, *ProcessState) []Option { return nil },
			wantErrOut:   []string{"FAILED"},
			wantNoErrOut: []string{"DRAINING"},
			wantOut:      "1 failed",
			wantDuring:   Idle,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w := newWorkspace(t)
			feature := filepath.Join(t.TempDir(), "deploy.feature")
			drain := make(chan struct{})
			var state ProcessState
			var during Activity
			forwarded := make(chan struct{})
			signal := fx.Decorate(func(e service.ExecutionService) service.ExecutionService {
				return drainForwardSignal{ExecutionService: e, forwarded: sync.OnceFunc(func() { close(forwarded) })}
			})
			wait := feedOnOpen(t, feature, "Feature: x\n  Scenario: Deploy waits\n    Given the project \"group/x\"\n", 2, func() {
				during = state.Activity()
				close(drain)
				if tt.wantDrainingLines > 0 {
					<-forwarded
				}
			})
			opts := append(tt.opts(drain, &state), func(o *options) { o.runGraph = []fx.Option{signal} })
			root := New(build.Name, build.Version, build.Hash, opts...)

			// Act
			r := executeWithErrOut(t, root, "run", "--config", w.cfg, feature, filepath.Join(t.TempDir(), "report"))
			wait()

			// Assert
			require.ErrorIs(t, r.err, errScenariosFailed)
			assert.Equal(t, tt.wantDuring, during)
			assert.Equal(t, Idle, state.Activity())
			for _, want := range tt.wantErrOut {
				assert.Contains(t, r.errOut, want)
			}
			for _, no := range tt.wantNoErrOut {
				assert.NotContains(t, r.errOut, no)
			}
			assert.Equal(t, tt.wantDrainingLines, strings.Count(r.errOut, "sauron: DRAINING"))
			assert.Contains(t, r.out, tt.wantOut)
		})
	}
}

// Each command fails on a directory named after the configured token, so its error would show the
// token.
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
			wantMsg: "project: stat ***/a.feature: no such file or directory",
		},
		{
			name: "validate",
			args: func(cfg, secretDir string) []string {
				return []string{"validate", "--config", cfg, secretDir + "/a.feature"}
			},
			wantErr: fs.ErrNotExist,
			wantMsg: "project: stat ***/a.feature: no such file or directory",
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
			r := executeWithErrOut(t, root, tt.args(filepath.Base(cfg), token)...)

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
			_, err := executeCommand(t, root, tt.args...)

			// Assert
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

func TestNewRootFlagsStayOnTheRoot(t *testing.T) {
	// Arrange
	root := New(build.Name, build.Version, build.Hash)

	// Act
	out, err := executeCommand(t, root, "run", "--help")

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

func TestServerConfigMakesHomesFolders(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, home string)
		wantMsg string
	}{
		{name: "a missing home is made with its folders", arrange: func(*testing.T, string) {}},
		{
			name:    "a home that is a file",
			arrange: func(t *testing.T, home string) { require.NoError(t, os.WriteFile(home, nil, 0o600)) },
			wantMsg: "home: ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := filepath.Join(t.TempDir(), "sauron")
			tt.arrange(t, home)
			t.Setenv("SAURON_HOME", home)

			// Act
			cfg, err := serverConfig(build, configFlags{file: writeConfig(t, specLocalRepository)})

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, home, cfg.Home)
			assert.DirExists(t, filepath.Join(home, "projects"))
			assert.DirExists(t, filepath.Join(home, "executions"))
		})
	}
}

func TestServeWith(t *testing.T) {
	const url = "http://127.0.0.1:4242/"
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
		m.On("Stop", live).Run(func(args mock.Arguments) { <-args.Get(0).(context.Context).Done() }).
			Return(fmt.Errorf("wait for execution X: %w", context.Canceled)).Once()
	}
	stopsOnce := func(m *servicemock.MockBasedExecutionService) { m.On("Stop", mock.Anything).Return(nil).Once() }
	nothingBefore := func(chan struct{}, context.CancelFunc) {}
	newStop := func() chan struct{} { return make(chan struct{}) }
	noStop := func() chan struct{} { return nil }
	tests := []struct {
		name     string
		writeErr error
		newStop  func() chan struct{}
		setup    func(*servicemock.MockBasedExecutionService)
		before   func(stop chan struct{}, cancel context.CancelFunc)
		signal   func(stop chan struct{}, cancel context.CancelFunc)
		wantErr  error
		wantMsg  string
	}{
		{
			name:    "a first Ctrl+C stops the executions with the live ctx",
			newStop: newStop,
			setup:   stopsWith(nil),
			before:  nothingBefore,
			signal:  func(stop chan struct{}, _ context.CancelFunc) { close(stop) },
		},
		{
			name:    "a second Ctrl+C ends the wait for the executions",
			newStop: newStop,
			setup:   waitsForCtx,
			before:  nothingBefore,
			signal: func(stop chan struct{}, cancel context.CancelFunc) {
				close(stop)
				synctest.Wait()
				cancel()
			},
			wantErr: context.Canceled,
			wantMsg: "serve: context canceled",
		},
		{
			name:    "a stop and an ended ctx both ready end with the ctx's error",
			newStop: newStop,
			setup:   stopsOnce,
			before: func(stop chan struct{}, cancel context.CancelFunc) {
				close(stop)
				cancel()
			},
			signal:  func(chan struct{}, context.CancelFunc) {},
			wantErr: context.Canceled,
			wantMsg: "serve: context canceled",
		},
		{
			// The signal handler closes the same channel for a SIGTERM while the server runs.
			name:    "a SIGTERM turned into a drain stops like a first Ctrl+C",
			newStop: newStop,
			setup:   stopsWith(nil),
			before:  nothingBefore,
			signal:  func(stop chan struct{}, _ context.CancelFunc) { close(stop) },
		},
		{
			name:    "a ctx that ends with no stop stops the executions with the ended ctx",
			newStop: newStop,
			setup:   stopsEnded,
			before:  nothingBefore,
			signal:  func(_ chan struct{}, cancel context.CancelFunc) { cancel() },
			wantErr: context.Canceled,
			wantMsg: "serve: context canceled",
		},
		{
			name:    "no drain given stops the executions once the ctx ends",
			newStop: noStop,
			setup:   stopsEnded,
			before:  nothingBefore,
			signal:  func(_ chan struct{}, cancel context.CancelFunc) { cancel() },
			wantErr: context.Canceled,
			wantMsg: "serve: context canceled",
		},
		{
			name:    "a failed shutdown is returned",
			newStop: newStop,
			setup:   stopsWith(errBoom),
			before:  nothingBefore,
			signal:  func(stop chan struct{}, _ context.CancelFunc) { close(stop) },
			wantErr: errBoom,
			wantMsg: "shut down: boom",
		},
		{
			name:     "the URL cannot be printed",
			writeErr: errWrite,
			newStop:  newStop,
			setup:    neverStopped,
			before:   nothingBefore,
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
				tt.before(stop, cancel)
				done := make(chan error, 1)
				go func() { done <- serveWith(ctx, out, url, stop, executions, nil) }()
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

type liveServer struct {
	url, base string
	done      chan error
}

// Returns once serve printed its URL.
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
	return liveServer{url: u.String(), base: "http://" + u.Host, done: done}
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

func TestServe(t *testing.T) {
	// Arrange
	t.Setenv("SAURON_LOG_LEVEL", "error")
	cfg := writeConfig(t, specLocalRepository)
	stop := make(chan struct{})
	var state ProcessState
	opened := make(chan int, 1)
	// The browser gets the printed address once the server answers on it.
	openBrowser := func(o *options) {
		o.openBrowser = func(url string) error {
			status, _ := get(t, newClient(t, false), url)
			opened <- status
			return nil
		}
	}
	root := New(build.Name, build.Version, build.Hash, WithDrain(stop, &state), openBrowser)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"--config", cfg})
	srv := startServing(t, func(out io.Writer) error {
		root.SetOut(out)
		return root.ExecuteContext(t.Context())
	})
	client := newClient(t, false)

	// Act
	browserStatus := <-opened
	pageStatus, _ := get(t, client, srv.url)
	infoStatus, infoBody := get(t, client, srv.base+"/api/v1/info")
	activityWhileServing := state.Activity()

	// Assert
	assert.Equal(t, http.StatusOK, browserStatus)
	assert.Equal(t, http.StatusOK, pageStatus)
	assert.Equal(t, http.StatusOK, infoStatus)
	var info struct {
		Engine             struct{ Name string } `json:"engine"`
		MaximumConcurrency int                   `json:"maximumConcurrency"`
	}
	require.NoError(t, json.Unmarshal([]byte(infoBody), &info))
	assert.Equal(t, "ci", info.Engine.Name)
	assert.Equal(t, runtime.GOMAXPROCS(0), info.MaximumConcurrency)
	assert.Equal(t, "http://127.0.0.1:"+os.Getenv("SAURON_WEB_PORT")+"/", srv.url)
	assert.Equal(t, Serving, activityWhileServing)
	t.Run("a first interrupt stops cleanly instead of cancelling", func(t *testing.T) {
		// Act
		close(stop)
		err := <-srv.done

		// Assert
		require.NoError(t, err)
		_, dialErr := net.Dial("tcp", strings.TrimPrefix(srv.base, "http://"))
		assert.Error(t, dialErr, "the port refuses connections")
		assert.Equal(t, Idle, state.Activity(), "a first signal cancels again once the server stopped")
	})
}

// What the operator reads after two signals while the server serves. The execution's feature file is a
// named pipe, which holds the run past its cancel until the second signal.
func TestServeTwoSignalsMessage(t *testing.T) {
	// Arrange
	t.Setenv("SAURON_LOG_LEVEL", "error")
	// The execution's report folder is made there and left, as the execution is never deleted.
	t.Setenv("TMPDIR", t.TempDir())
	cfg := writeConfig(t, specLocalRepository)
	dir := t.TempDir()
	t.Setenv("SAURON_HOME", dir)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "projects", "smoke"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "projects", "smoke", "index.yaml"), []byte(projectIndex), 0o600))
	feature := filepath.Join(dir, "projects", "smoke", "deploy.feature")
	reading, release := make(chan struct{}), make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	// Create validates the file, scans its parameters and counts its scenarios; the run's read is the fourth.
	wait := feedOnOpen(t, feature, "Feature: x\n  Scenario: Deploy waits\n    Given the project \"group/x\"\n", 4, func() {
		close(reading)
		<-release
	})
	t.Cleanup(wait)
	t.Cleanup(releaseOnce)
	stop := make(chan struct{})
	root := New(build.Name, build.Version, build.Hash, WithDrain(stop, new(ProcessState)))
	root.SetErr(io.Discard)
	root.SetArgs([]string{"--config", cfg, "--no-browser"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	srv := startServing(t, func(out io.Writer) error {
		root.SetOut(out)
		return root.ExecuteContext(ctx)
	})
	client := newClient(t, true)
	get(t, client, srv.url)
	id := createExecution(t, client, srv.base, `{"name":"Release check","project":"smoke"}`)
	<-reading
	close(stop)
	require.Eventually(t, func() bool {
		_, body := get(t, client, srv.base+"/api/v1/execution/"+id)
		var got struct{ State string }
		return json.Unmarshal([]byte(body), &got) == nil && got.State == "CANCELLING"
	}, 10*time.Second, 10*time.Millisecond)

	// Act
	cancel()
	releaseOnce()
	err := <-srv.done

	// Assert
	require.EqualError(t, err, "serve: context canceled")
}

func createExecution(t *testing.T, c *http.Client, base, body string) string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, base+"/api/v1/execution", strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var created struct{ ID string }
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&created))
	return created.ID
}

func TestNewServesWhileServing(t *testing.T) {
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
			var state ProcessState
			root := New(build.Name, build.Version, build.Hash, WithDrain(make(chan struct{}), &state))

			// Act
			_, err := executeCommand(t, root, tt.args(cfg, t.TempDir())...)

			// Assert
			require.Error(t, err)
			assert.Equal(t, Idle, state.Activity())
		})
	}
}

func TestServeWarnsWhenTheBrowserCannotBeOpened(t *testing.T) {
	// Arrange
	cfg, err := serverConfig(build, configFlags{file: writeConfig(t, specLocalRepository)})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var errOut lockedBuffer
	var opened string
	srv := startServing(t, func(out io.Writer) error {
		return serve(ctx, out, build, cfg, newOptions(nil).drain, func(url string) error {
			opened = url
			return errors.New("open the browser: exec: \"xdg-open\": executable file not found in $PATH")
		}, fx.Decorate(fx.Annotate(func() zapcore.WriteSyncer { return zapcore.AddSync(&errOut) }, fx.ResultTags(`name:"stderr"`))))
	})
	status, _ := get(t, newClient(t, true), srv.url)

	// Act
	cancel()
	err = <-srv.done

	// Assert
	require.EqualError(t, err, "serve: context canceled")
	assert.Equal(t, http.StatusOK, status, "the server carries on")
	assert.Equal(t, srv.url, opened)
	assert.Contains(t, errOut.String(), "the browser cannot be opened")
	assert.Contains(t, errOut.String(), "xdg-open")
}

func TestServeRefusesAPortInUse(t *testing.T) {
	// Arrange
	cfg, err := serverConfig(build, configFlags{file: writeConfig(t, specLocalRepository)})
	require.NoError(t, err)
	taken, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(cfg.Web.Port))
	require.NoError(t, err)
	defer func() { _ = taken.Close() }()

	// Act
	err = serve(t.Context(), io.Discard, build, cfg, newOptions(nil).drain, nil)

	// Assert
	require.Error(t, err)
	assert.ErrorIs(t, err, syscall.EADDRINUSE)
	assert.False(t, IsUsage(err))
	assert.Contains(t, err.Error(), "the web app cannot start: port "+strconv.Itoa(cfg.Web.Port)+" of 127.0.0.1 is in use; choose another with --port or web.port")
}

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
		return serve(ctx, out, build, cfg, newOptions(nil).drain, nil, fx.Decorate(fx.Annotate(func() zapcore.WriteSyncer { return zapcore.AddSync(&errOut) }, fx.ResultTags(`name:"stderr"`))))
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
	assert.NotContains(t, log, repositoryToken)
}
