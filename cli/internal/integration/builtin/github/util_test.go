package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

const (
	testOwner = "acme"
	testName  = "web"
	repoPath  = "/repos/acme/web"
	testSHA   = "4f2a9c1"
)

const testRun int64 = 901

var (
	errBoom = errors.New("boom")
	// notFound and failure are GitHub's answers to a call for something that does not
	// exist and to one that fails.
	notFound = map[string]string{"message": "Not Found"}
	failure  = map[string]any{"message": "Server Error"}
)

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

// on answers method and path, relative to the repository, with body as JSON.
func (f *fakeGitHub) on(method, path string, status int, body any) {
	f.handle(method, path, func(w http.ResponseWriter, _ *http.Request) { reply(w, status, body) })
}

func (f *fakeGitHub) handle(method, path string, h http.HandlerFunc) {
	f.mux.HandleFunc(method+" "+repoPath+path, h)
}

// paged answers path with pages[0], and the page named by the query with the next one,
// linked as GitHub links them; each page is {key: items}.
func (f *fakeGitHub) paged(path, key string, pages ...[]map[string]any) {
	f.handle("GET", path, func(w http.ResponseWriter, r *http.Request) {
		page := 1
		if q := r.URL.Query().Get("page"); q != "" {
			page, _ = strconv.Atoi(q)
		}
		if page < len(pages) {
			w.Header().Set("Link", fmt.Sprintf(`<https://github.test%s%s?page=%d>; rel="next"`, repoPath, path, page+1))
		}
		reply(w, http.StatusOK, map[string]any{key: pages[page-1]})
	})
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if body != nil {
		_ = json.NewEncoder(w).Encode(body)
	}
}

func decode(t *testing.T, r *http.Request, v any) {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(b, v))
}

func openState(t *testing.T) *runtime.State {
	t.Helper()
	s := runtime.NewState()
	s.Open()
	return s
}

func newRepository(t *testing.T) (*Repository, *fakeGitHub) {
	return newRepositoryOn(t, openState(t))
}

func newRepositoryOn(t *testing.T, s *runtime.State) (*Repository, *fakeGitHub) {
	f := newFake(t)
	r := NewRepository(f.client, s)
	r.state.owner, r.state.name = testOwner, testName
	r.state.project = &gh.Repository{DefaultBranch: new("main")}
	return r, f
}

func newEngine(t *testing.T) (*CI, *fakeGitHub) {
	return newEngineOn(t, openState(t))
}

func newEngineOn(t *testing.T, s *runtime.State) (*CI, *fakeGitHub) {
	f := newFake(t)
	c := NewCI(f.client, f.client.Client(), s)
	c.state.owner, c.state.name = testOwner, testName
	c.state.project = &gh.Repository{DefaultBranch: new("main")}
	return c, f
}

func newWorkflowEngine(t *testing.T) (*CI, *fakeGitHub) {
	e, f := newEngine(t)
	require.NoError(t, e.Started(testRun, "", ""))
	e.state.undo = lifecycle.Undo{} // as if an earlier test step had created it
	return e, f
}

// expectCanceled: GitHub accepts a cancel with 202.
func expectCanceled(f *fakeGitHub) {
	f.on("GET", "/actions/runs/901", http.StatusOK, map[string]any{"id": testRun, "status": "in_progress"})
	f.on("POST", "/actions/runs/901/cancel", http.StatusAccepted, map[string]any{})
}

// using names the workflow the scenario uses, unless name is empty.
func using(t *testing.T, e *CI, name string) {
	t.Helper()
	if name == "" {
		return
	}
	g, err := step.ParseGlob(name)
	require.NoError(t, err)
	_, err = e.UsingWorkflow(t.Context(), g)
	require.NoError(t, err)
}

func runOf(t *testing.T, e *CI) int64 {
	t.Helper()
	id, known := e.Known()
	require.True(t, known, "the engine knows its run")
	return id
}
