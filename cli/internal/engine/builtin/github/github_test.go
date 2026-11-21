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

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/plugin"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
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
	f := newFake(t)
	r := NewRepository(f.client, workflow.NewState())
	r.state.owner, r.state.name = testOwner, testName
	r.state.project = &gh.Repository{DefaultBranch: new("main")}
	return r, f
}

// newEngine returns an Engine whose scenario named acme/web and has no run yet.
func newEngine(t *testing.T) (*Engine, *fakeGitHub) {
	r, f := newRepository(t)
	return r.Engine(), f
}

// newWorkflowEngine returns an Engine whose scenario created testRun.
func newWorkflowEngine(t *testing.T) (*Engine, *fakeGitHub) {
	e, f := newEngine(t)
	require.NoError(t, e.Started(testRun, ""))
	e.state.resources = nil // as if an earlier test step had created it
	return e, f
}

// using names the workflow the scenario uses.
func using(t *testing.T, e *Engine, name string) {
	t.Helper()
	_, err := e.UsingWorkflow(t.Context(), name)
	require.NoError(t, err)
}

// runOf returns the run the engine's expectations refer to, which it must know.
func runOf(t *testing.T, e *Engine) int64 {
	t.Helper()
	id, known := e.Known()
	require.True(t, known, "the engine knows its run")
	return id
}

// recordRef records ref in the engine's shared state, as a repository does.
func recordRef(t *testing.T, e *Engine, ref plugin.GitRef) {
	t.Helper()
	require.NoError(t, e.shared.WithGitRef(ref))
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
func gherkinTable(rows ...[]string) *godog.Table {
	t := &godog.Table{}
	for _, r := range rows {
		row := &messages.PickleTableRow{}
		for _, v := range r {
			row.Cells = append(row.Cells, &messages.PickleTableCell{Value: v})
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

func TestRepositoryAndEngineImplementTheContract(t *testing.T) {
	// Arrange
	r := NewRepository(newFake(t).client, workflow.NewState())

	// Act
	e := r.Engine()

	// Assert
	assert.Implements(t, (*workflow.Repository)(nil), r)
	assert.Implements(t, (*workflow.GitEngine)(nil), e)
	assert.Implements(t, (*workflow.NegatedGitEngine)(nil), e.NotGit())
}

func TestRepositoryEngineSharesTheScenario(t *testing.T) {
	// Arrange
	r := NewRepository(newFake(t).client, workflow.NewState())

	// Act
	e := r.Engine()

	// Assert
	assert.Same(t, r.client, e.client)
	assert.Same(t, r.state, e.state)
	assert.Equal(t, r.shared, e.shared)
	assert.False(t, e.IsNegated())
}

func TestEngineNegated(t *testing.T) {
	tests := []struct {
		name   string
		negate func(*Engine) any
	}{
		{"Not", func(e *Engine) any { return e.Not() }},
		{"NotGit", func(e *Engine) any { return e.NotGit() }},
		{"Not of a negated value", func(e *Engine) any { return e.negated().Not() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, _ := newEngine(t)

			// Act
			got := tt.negate(e)

			// Assert
			n, ok := got.(*Engine)
			require.True(t, ok, "returned %T", got)
			assert.True(t, n.IsNegated())
			assert.Same(t, e.state, n.state)
			assert.False(t, e.IsNegated(), "the positive form is left as it is")
		})
	}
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
