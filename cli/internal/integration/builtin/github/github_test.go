package github

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/state"
	"github.com/delfimarime/hecate/cli/internal/kit/undo"
	"github.com/delfimarime/hecate/cli/internal/workflow"
	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

// The repository every test works on, and its API path.
const (
	testOwner = "acme"
	testName  = "web"
	repoPath  = "/repos/acme/web"
)

const testRun int64 = 901

// inProcess serves requests with a handler in the test's goroutine: no socket, and no
// goroutine left behind, so it works inside a synctest bubble.
type inProcess struct {
	h http.Handler
}

func (p inProcess) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	p.h.ServeHTTP(rec, r)
	return rec.Result(), nil
}

// fakeGitHub is GitHub's API as the routes a test registers answer it. A request no
// route answers fails the test.
type fakeGitHub struct {
	t      *testing.T
	mux    *http.ServeMux
	client *gh.Client
}

func newFake(t *testing.T) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{t: t, mux: http.NewServeMux()}
	f.mux.HandleFunc("/", func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
	})
	c, err := gh.NewClient(gh.WithHTTPClient(&http.Client{Transport: inProcess{f.mux}}), gh.WithURLs(new("https://github.test/"), nil))
	require.NoError(t, err)
	f.client = c
	return f
}

// on answers method and path, relative to the repository, with status and body as
// JSON.
func (f *fakeGitHub) on(method, path string, status int, body any) {
	f.handle(method, path, func(w http.ResponseWriter, _ *http.Request) { reply(w, status, body) })
}

// handle answers method and path, relative to the repository, with h.
func (f *fakeGitHub) handle(method, path string, h http.HandlerFunc) {
	f.mux.HandleFunc(method+" "+repoPath+path, h)
}

// reply writes body as JSON with status.
func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if body != nil {
		_ = json.NewEncoder(w).Encode(body)
	}
}

// decode reads a request's JSON body into v.
func decode(t *testing.T, r *http.Request, v any) {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(b, v))
}

// notFound is GitHub's answer for something that does not exist.
var notFound = map[string]string{"message": "Not Found"}

// newRepository returns a Repository whose scenario named acme/web, with main as its
// default branch, and the fake behind it.
func newRepository(t *testing.T) (*Repository, *fakeGitHub) {
	return newRepositoryOn(t, openState(t))
}

// newRepositoryOn is newRepository on the scenario State s.
func newRepositoryOn(t *testing.T, s *state.State) (*Repository, *fakeGitHub) {
	f := newFake(t)
	r := NewRepository(f.client, s)
	r.state.owner, r.state.name = testOwner, testName
	r.state.project = &gh.Repository{DefaultBranch: new("main")}
	return r, f
}

// newEngine returns a CI whose scenario named acme/web and has no run yet.
func newEngine(t *testing.T) (*CI, *fakeGitHub) {
	return newEngineOn(t, openState(t))
}

// newEngineOn is newEngine on the scenario State s.
func newEngineOn(t *testing.T, s *state.State) (*CI, *fakeGitHub) {
	f := newFake(t)
	c := NewCI(f.client, s)
	c.state.owner, c.state.name = testOwner, testName
	c.state.project = &gh.Repository{DefaultBranch: new("main")}
	return c, f
}

// newWorkflowEngine returns an Engine whose scenario created testRun.
func newWorkflowEngine(t *testing.T) (*CI, *fakeGitHub) {
	e, f := newEngine(t)
	require.NoError(t, e.Started(testRun, "", ""))
	e.state.undo = undo.Stack{} // as if an earlier test step had created it
	return e, f
}

// expectCanceled expects cleanup to find testRun in progress and cancel it. GitHub
// accepts a cancel with 202.
func expectCanceled(f *fakeGitHub) {
	f.on("GET", "/actions/runs/901", http.StatusOK, map[string]any{"id": testRun, "status": "in_progress"})
	f.on("POST", "/actions/runs/901/cancel", http.StatusAccepted, map[string]any{})
}

// using names the workflow the scenario uses.
func using(t *testing.T, e *CI, name string) {
	t.Helper()
	_, err := e.UsingWorkflow(t.Context(), name)
	require.NoError(t, err)
}

// runOf returns the run the engine's expectations refer to, which it must know.
func runOf(t *testing.T, e *CI) int64 {
	t.Helper()
	id, known := e.Known()
	require.True(t, known, "the engine knows its run")
	return id
}

// inBubble runs f on a fake clock, with a ctx that ends after a minute, so watches
// finish at once.
func inBubble(t *testing.T, f func(t *testing.T, ctx context.Context)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		f(t, ctx)
	})
}

// gherkinTable builds a sentence table from its rows, the header first.
func gherkinTable(rows ...[]string) notation.Table {
	return notation.Table{Header: rows[0], Rows: rows[1:]}
}

func TestContracts(t *testing.T) {
	// Arrange
	client := newFake(t).client

	// Act
	r, c := NewRepository(client, openState(t)), NewCI(client, openState(t))

	// Assert
	assert.Implements(t, (*workflow.Repository)(nil), r)
	assert.NotImplements(t, (*workflow.GitEngine)(nil), r, "a repository alone has no CI")
	assert.Implements(t, (*workflow.GitEngine)(nil), c)
}

func TestIsNotFound(t *testing.T) {
	tests := []struct {
		name   string
		status int
		want   bool
	}{
		{"not found", http.StatusNotFound, true},
		{"forbidden", http.StatusForbidden, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			f := newFake(t)
			f.on("GET", "", tt.status, notFound)

			// Act
			_, resp, err := f.client.Repositories.Get(t.Context(), testOwner, testName)

			// Assert
			assert.Equal(t, tt.want, isNotFound(resp, err))
		})
	}
}

// openState returns a scenario's State, open as while a step runs.
func openState(t *testing.T) *state.State {
	t.Helper()
	s := state.New()
	require.NoError(t, s.Open())
	return s
}
