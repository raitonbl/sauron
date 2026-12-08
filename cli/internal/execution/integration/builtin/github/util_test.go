package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	builtinmock "github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

const (
	testOwner = "acme"
	testName  = "web"
	repoPath  = "/repos/acme/web"
	testSHA   = "4f2a9c1"
)

const testRun int64 = 901

var (
	errBoom  = errors.New("boom")
	notFound = map[string]string{"message": "Not Found"}
	failure  = map[string]any{"message": "Server Error"}
)

// A fake clock and a ctx that ends after a minute, so watches finish at once.
func inBubble(t *testing.T, f func(t *testing.T, ctx context.Context)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		f(t, ctx)
	})
}

// A request no expectation answers fails the test.
type mockedGitHub struct {
	client *gh.Client
	rt     *builtinmock.MockBasedRoundTripper
}

func newMockedGitHub(t *testing.T) *mockedGitHub {
	t.Helper()
	rt := &builtinmock.MockBasedRoundTripper{}
	rt.Test(t)
	c, err := gh.NewClient(gh.WithHTTPClient(&http.Client{Transport: rt}), gh.WithURLs(new("https://github.test/"), nil))
	require.NoError(t, err)
	return &mockedGitHub{client: c, rt: rt}
}

// path is relative to the repository; body is sent as JSON.
func (f *mockedGitHub) on(method, path string, status int, body any) {
	f.respond(method, path, jsonResponse(status, body))
}

func (f *mockedGitHub) respond(method, path string, respond func(*http.Request) (*http.Response, error)) {
	f.rt.On("RoundTrip", request(method, repoPath+path)).Return(respond)
}

// Answers path with pages[0], and the page named by the query with the next one, linked as GitHub
// links them; each page is {key: items}.
func (f *mockedGitHub) paged(path, key string, pages ...[]map[string]any) {
	f.respond("GET", path, func(r *http.Request) (*http.Response, error) {
		page := 1
		if q := r.URL.Query().Get("page"); q != "" {
			page, _ = strconv.Atoi(q)
		}
		h := http.Header{}
		if page < len(pages) {
			h.Set("Link", fmt.Sprintf(`<https://github.test%s%s?page=%d>; rel="next"`, repoPath, path, page+1))
		}
		return jsonResponseWith(h, http.StatusOK, map[string]any{key: pages[page-1]})(r)
	})
}

func decode(t *testing.T, r *http.Request, v any) {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(b, v))
}

const commitMessage = "test(sauron): change made by sauron-cli execution nightly (01JDZ8AAAAAAAAAAAAAAAAAAAA)"

func openState(t *testing.T) *runtime.State {
	t.Helper()
	s := runtime.NewState()
	s.SetCommitMessage(commitMessage)
	s.Open()
	return s
}

func newRepository(t *testing.T) (*Repository, *mockedGitHub) {
	return newRepositoryOn(t, openState(t))
}

func newRepositoryOn(t *testing.T, s *runtime.State) (*Repository, *mockedGitHub) {
	f := newMockedGitHub(t)
	r := NewRepository(f.client, s)
	r.state.owner, r.state.name = testOwner, testName
	r.state.project = &gh.Repository{DefaultBranch: new("main")}
	return r, f
}

func newEngine(t *testing.T) (*CI, *mockedGitHub) {
	return newEngineOn(t, openState(t))
}

func newEngineOn(t *testing.T, s *runtime.State) (*CI, *mockedGitHub) {
	f := newMockedGitHub(t)
	c := NewCI(f.client, f.client.Client(), s)
	c.state.owner, c.state.name = testOwner, testName
	c.state.project = &gh.Repository{DefaultBranch: new("main")}
	return c, f
}

func newWorkflowEngine(t *testing.T) (*CI, *mockedGitHub) {
	e, f := newEngine(t)
	require.NoError(t, e.RunStarted(lifecycle.RunCandidate[int64]{ID: testRun}))
	e.state.undo = lifecycle.UndoStack{} // as if an earlier test step had created it
	return e, f
}

// GitHub accepts a cancel with 202.
func expectCanceled(f *mockedGitHub) {
	f.on("GET", "/actions/runs/901", http.StatusOK, map[string]any{"id": testRun, "status": "in_progress"})
	f.on("POST", "/actions/runs/901/cancel", http.StatusAccepted, map[string]any{})
}

// Does nothing when name is empty.
func useWorkflow(t *testing.T, e *CI, name string) {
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
	id, known := e.KnownRun()
	require.True(t, known, "the engine knows its run")
	return id
}

// target is a path ("/repos/…") or host and path ("blob.test/signed/2"); the query is ignored.
func request(method, target string) any {
	return mock.MatchedBy(func(r *http.Request) bool {
		if r.Method != method {
			return false
		}
		if strings.HasPrefix(target, "/") {
			return r.URL.Path == target
		}
		return r.URL.Host+r.URL.Path == target
	})
}

func response(status int, header http.Header, body string) func(*http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		reader := io.NopCloser(strings.NewReader(body))
		if body == "" {
			reader = http.NoBody
		}
		if header == nil {
			header = http.Header{}
		}
		return &http.Response{
			StatusCode:    status,
			Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Proto:         "HTTP/1.1",
			ProtoMajor:    1,
			ProtoMinor:    1,
			Header:        header.Clone(),
			Body:          reader,
			ContentLength: int64(len(body)),
			Request:       r,
		}, nil
	}
}

// A nil body sends none.
func jsonResponse(status int, body any) func(*http.Request) (*http.Response, error) {
	return jsonResponseWith(nil, status, body)
}

func jsonResponseWith(header http.Header, status int, body any) func(*http.Request) (*http.Response, error) {
	h := header.Clone()
	if h == nil {
		h = http.Header{}
	}
	h.Set("Content-Type", "application/json")
	if body == nil {
		return response(status, h, "")
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	return response(status, h, string(encoded)+"\n")
}

func redirectTo(status int, location string) func(*http.Request) (*http.Response, error) {
	return response(status, http.Header{"Location": {location}}, "")
}

func transportError(err error) func(*http.Request) (*http.Response, error) {
	return func(*http.Request) (*http.Response, error) { return nil, err }
}
