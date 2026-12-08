package gitlab

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"

	builtinmock "github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

const (
	testSHA            = "4f2a9c1"
	testPipeline int64 = 901
)

var (
	testProject = &gl.Project{ID: 7, PathWithNamespace: "group/x", DefaultBranch: "main"}
	errBoom     = errors.New("boom")
)

// Each service mock is checked at the test's end for the calls it expects exactly once; rt answers
// the client's own HTTP requests, of which no test here expects any.
type mockedGitLab struct {
	client          *gl.Client
	rt              *builtinmock.MockBasedRoundTripper
	pipelines       *MockBasedPipelinesService
	jobs            *MockBasedJobsService
	commits         *MockBasedCommitsService
	branches        *MockBasedBranchesService
	mergeRequests   *MockBasedMergeRequestsService
	repositoryFiles *MockBasedRepositoryFilesService
	projects        *MockBasedProjectsService
	graphQL         *MockBasedGraphQL
	variables       *MockBasedProjectVariablesService
}

func newMockedGitLab(t *testing.T) *mockedGitLab {
	t.Helper()
	rt := &builtinmock.MockBasedRoundTripper{}
	rt.Test(t)
	c, err := gl.NewClient("token", gl.WithBaseURL("https://gitlab.test/api/v4"), gl.WithHTTPClient(NewTokenSafeHTTPClient(&http.Client{Transport: rt})))
	require.NoError(t, err)
	m := &mockedGitLab{
		client:          c,
		rt:              rt,
		pipelines:       &MockBasedPipelinesService{},
		jobs:            &MockBasedJobsService{},
		commits:         &MockBasedCommitsService{},
		branches:        &MockBasedBranchesService{},
		mergeRequests:   &MockBasedMergeRequestsService{},
		repositoryFiles: &MockBasedRepositoryFilesService{},
		projects:        &MockBasedProjectsService{},
		graphQL:         &MockBasedGraphQL{},
		variables:       &MockBasedProjectVariablesService{},
	}
	for _, svc := range []interface {
		Test(mock.TestingT)
		AssertExpectations(mock.TestingT) bool
	}{m.pipelines, m.jobs, m.commits, m.branches, m.mergeRequests, m.repositoryFiles, m.projects, m.graphQL, m.variables} {
		svc.Test(t)
		t.Cleanup(func() { svc.AssertExpectations(t) })
	}
	c.Pipelines, c.Jobs, c.Commits, c.Branches = m.pipelines, m.jobs, m.commits, m.branches
	c.MergeRequests, c.RepositoryFiles, c.Projects, c.GraphQL = m.mergeRequests, m.repositoryFiles, m.projects, m.graphQL
	c.ProjectVariables = m.variables
	return m
}

// A fake clock and a ctx that ends after a minute, so watches finish at once.
func inBubble(t *testing.T, f func(t *testing.T, ctx context.Context)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		f(t, ctx)
	})
}

const commitMessage = "test(sauron): change made by sauron-cli execution nightly (01JDZ8AAAAAAAAAAAAAAAAAAAA)"

func openState(t *testing.T) *runtime.State {
	t.Helper()
	s := runtime.NewState()
	s.SetCommitMessage(commitMessage)
	s.Open()
	return s
}

func newRepository(t *testing.T) (*Repository, *mockedGitLab) {
	return newRepositoryOn(t, openState(t))
}

func newRepositoryOn(t *testing.T, s *runtime.State) (*Repository, *mockedGitLab) {
	tc := newMockedGitLab(t)
	api := NewRepository(tc.client, s)
	api.state.project = testProject
	return api, tc
}

func newEngine(t *testing.T) (*CI, *mockedGitLab) {
	return newEngineOn(t, openState(t))
}

func newEngineOn(t *testing.T, s *runtime.State) (*CI, *mockedGitLab) {
	tc := newMockedGitLab(t)
	api := NewCI(tc.client, s)
	api.state.project = testProject
	return api, tc
}

func newWorkflowEngine(t *testing.T) (*CI, *mockedGitLab) {
	api, tc := newEngine(t)
	startTestPipeline(t, api)
	return api, tc
}

// Acts as if an earlier test step had created testPipeline: nothing to undo.
func startTestPipeline(t *testing.T, api *CI) {
	t.Helper()
	require.NoError(t, api.RunStarted(lifecycle.RunCandidate[int64]{ID: testPipeline}))
	api.state.undo = lifecycle.UndoStack{}
}

func expectCanceled(tc *mockedGitLab) {
	tc.pipelines.On("GetPipeline", testProject.ID, testPipeline, mock.Anything).Return(&gl.Pipeline{ID: testPipeline, Status: "running"}, &gl.Response{}, nil).Once()
	tc.pipelines.On("CancelPipelineBuild", testProject.ID, testPipeline, mock.Anything).Return(&gl.Pipeline{}, &gl.Response{}, nil).Once()
}

func pipelineOf(t *testing.T, api *CI) int64 {
	t.Helper()
	id, known := api.KnownRun()
	require.True(t, known, "the engine knows its pipeline")
	return id
}

// Each listing of testPipeline's jobs returns the next poll, then the last one again.
func expectJobs(tc *mockedGitLab, polls ...[]*gl.Job) {
	for i, jobs := range polls {
		call := tc.jobs.On("ListPipelineJobs", testProject.ID, testPipeline, mock.Anything, mock.Anything).
			Return(jobs, &gl.Response{}, nil)
		if i < len(polls)-1 {
			call.Once()
		}
		call.Maybe()
	}
}

// Each read of testPipeline returns the next poll, then the last one again.
func expectPipeline(tc *mockedGitLab, polls ...*gl.Pipeline) {
	for i, p := range polls {
		call := tc.pipelines.On("GetPipeline", testProject.ID, testPipeline, mock.Anything).
			Return(p, &gl.Response{}, nil)
		if i < len(polls)-1 {
			call.Once()
		}
		call.Maybe()
	}
}

// target is a path ("/api/v4/…") or host and path ("storage.other/blob"); the query is ignored.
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
			Header:        header.Clone(),
			Body:          reader,
			ContentLength: int64(len(body)),
			Request:       r,
		}, nil
	}
}

// A response body read in parts, then ending with end (io.EOF for a whole body, io.ErrUnexpectedEOF
// for one cut short, as the transport reports a connection closed before Content-Length).
type chunkedBody struct {
	parts []string
	end   error
}

func (c *chunkedBody) Read(p []byte) (int, error) {
	if len(c.parts) == 0 {
		return 0, c.end
	}
	n := copy(p, c.parts[0])
	c.parts[0] = c.parts[0][n:]
	if c.parts[0] == "" {
		c.parts = c.parts[1:]
	}
	return n, nil
}

func (c *chunkedBody) Close() error { return nil }
