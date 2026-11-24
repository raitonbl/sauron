package gitlab

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"
	"go.uber.org/mock/gomock"

	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

const (
	testSHA            = "4f2a9c1"
	testPipeline int64 = 901
)

var (
	testProject = &gl.Project{ID: 7, PathWithNamespace: "group/x", DefaultBranch: "main"}
	errBoom     = errors.New("boom")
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

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errBoom }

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

func openState(t *testing.T) *runtime.State {
	t.Helper()
	s := runtime.NewState()
	s.Open()
	return s
}

func newRepository(t *testing.T) (*Repository, *gltest.TestClient) {
	return newRepositoryOn(t, openState(t))
}

func newRepositoryOn(t *testing.T, s *runtime.State) (*Repository, *gltest.TestClient) {
	tc := gltest.NewTestClient(t)
	api := NewRepository(tc.Client, s)
	api.state.project = testProject
	return api, tc
}

func newEngine(t *testing.T) (*CI, *gltest.TestClient) {
	return newEngineOn(t, openState(t))
}

func newEngineOn(t *testing.T, s *runtime.State) (*CI, *gltest.TestClient) {
	tc := gltest.NewTestClient(t)
	api := NewCI(tc.Client, s)
	api.state.project = testProject
	return api, tc
}

func newWorkflowEngine(t *testing.T) (*CI, *gltest.TestClient) {
	api, tc := newEngine(t)
	started(t, api)
	return api, tc
}

// started is as if an earlier test step had created testPipeline: nothing to undo.
func started(t *testing.T, api *CI) {
	t.Helper()
	require.NoError(t, api.Started(testPipeline, "", ""))
	api.state.undo = lifecycle.Undo{}
}

func expectCanceled(tc *gltest.TestClient) {
	tc.MockPipelines.EXPECT().GetPipeline(testProject.ID, testPipeline, gomock.Any()).Return(&gl.Pipeline{ID: testPipeline, Status: "running"}, &gl.Response{}, nil)
	tc.MockPipelines.EXPECT().CancelPipelineBuild(testProject.ID, testPipeline, gomock.Any()).Return(&gl.Pipeline{}, &gl.Response{}, nil)
}

func pipelineOf(t *testing.T, api *CI) int64 {
	t.Helper()
	id, known := api.Known()
	require.True(t, known, "the engine knows its pipeline")
	return id
}

// expectJobs makes each listing of testPipeline's jobs return the next poll, then the
// last one again.
func expectJobs(tc *gltest.TestClient, polls ...[]*gl.Job) {
	for i, jobs := range polls {
		tc.MockJobs.EXPECT().
			ListPipelineJobs(testProject.ID, testPipeline, gomock.Any(), gomock.Any()).
			Return(jobs, &gl.Response{}, nil).
			MaxTimes(servings(i, len(polls)))
	}
}

// servings is how many calls poll i of n answers. gomock serves expectations in the
// order they were declared, so every poll but the last answers once.
func servings(i, n int) int {
	if i < n-1 {
		return 1
	}
	return math.MaxInt32
}

// expectPipeline makes each read of testPipeline return the next poll, then the last
// one again.
func expectPipeline(tc *gltest.TestClient, polls ...*gl.Pipeline) {
	for i, p := range polls {
		tc.MockPipelines.EXPECT().
			GetPipeline(testProject.ID, testPipeline, gomock.Any()).
			Return(p, &gl.Response{}, nil).
			MaxTimes(servings(i, len(polls)))
	}
}
