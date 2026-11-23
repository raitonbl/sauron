package gitlab

import (
	"context"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"
	"go.uber.org/mock/gomock"

	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

var testProject = &gl.Project{ID: 7, PathWithNamespace: "group/x", DefaultBranch: "main"}

const testPipeline int64 = 901

// newRepository returns a Repository whose scenario named testProject and has run no
// action yet, and the mocks behind it.
func newRepository(t *testing.T) (*Repository, *gltest.TestClient) {
	return newRepositoryOn(t, openState(t))
}

// newRepositoryOn is newRepository on the scenario State s.
func newRepositoryOn(t *testing.T, s *runtime.State) (*Repository, *gltest.TestClient) {
	tc := gltest.NewTestClient(t)
	api := NewRepository(tc.Client, s)
	api.state.project = testProject
	return api, tc
}

// newEngine returns a CI whose scenario named testProject and has no workflow yet, and
// the mocks behind it.
func newEngine(t *testing.T) (*CI, *gltest.TestClient) {
	return newEngineOn(t, openState(t))
}

// newEngineOn is newEngine on the scenario State s.
func newEngineOn(t *testing.T, s *runtime.State) (*CI, *gltest.TestClient) {
	tc := gltest.NewTestClient(t)
	api := NewCI(tc.Client, s)
	api.state.project = testProject
	return api, tc
}

// newWorkflowEngine returns an Engine whose scenario named testProject and created
// testPipeline, and the mocks behind it.
func newWorkflowEngine(t *testing.T) (*CI, *gltest.TestClient) {
	api, tc := newEngine(t)
	require.NoError(t, api.Started(testPipeline, "", ""))
	api.state.undo = lifecycle.Undo{} // as if an earlier test step had created it
	return api, tc
}

// expectCanceled expects cleanup to find testPipeline running and cancel it.
func expectCanceled(tc *gltest.TestClient) {
	tc.MockPipelines.EXPECT().GetPipeline(testProject.ID, testPipeline, gomock.Any()).Return(&gl.Pipeline{ID: testPipeline, Status: "running"}, &gl.Response{}, nil)
	tc.MockPipelines.EXPECT().CancelPipelineBuild(testProject.ID, testPipeline, gomock.Any()).Return(&gl.Pipeline{}, &gl.Response{}, nil)
}

// pipelineOf returns the pipeline the engine's expectations refer to, which it must
// know.
func pipelineOf(t *testing.T, api *CI) int64 {
	t.Helper()
	id, known := api.Known()
	require.True(t, known, "the engine knows its pipeline")
	return id
}

// inBubble runs f on a fake clock, with a ctx that ends after timeout, so watches
// finish at once.
func inBubble(t *testing.T, timeout time.Duration, f func(t *testing.T, ctx context.Context)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), timeout)
		defer cancel()
		f(t, ctx)
	})
}

func TestContracts(t *testing.T) {
	// Arrange
	client := gltest.NewTestClient(t).Client

	// Act
	r, c := NewRepository(client, openState(t)), NewCI(client, openState(t))

	// Assert
	assert.Implements(t, (*service.Repository)(nil), r)
	assert.NotImplements(t, (*service.GitEngine)(nil), r, "a repository alone has no CI")
	assert.Implements(t, (*service.GitEngine)(nil), c)
}

func TestNewRepositoryGivesEachValueItsOwnState(t *testing.T) {
	// Arrange
	client := gltest.NewTestClient(t).Client

	// Act
	a, b := NewRepository(client, openState(t)), NewRepository(client, openState(t))

	// Assert
	require.NotNil(t, a.state)
	assert.NotSame(t, a.state, b.state)
}

// openState returns a scenario's State, open as while a step runs.
func openState(t *testing.T) *runtime.State {
	t.Helper()
	s := runtime.NewState()
	require.NoError(t, s.Open())
	return s
}

func TestNewHTTPClient(t *testing.T) {
	tests := []struct {
		name       string
		policy     func(*http.Request, []*http.Request) error
		wantStatus int
		wantErr    string
	}{
		{name: "the client's own policy still decides", policy: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, wantStatus: http.StatusFound},
		{name: "without one, Go's limit applies", wantErr: "gitlab: stopped after 10 redirects"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			loop := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/again", http.StatusFound) })
			hc := NewHTTPClient(&http.Client{Transport: inProcess{loop}, CheckRedirect: tt.policy})
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://gitlab.test/api/v4/x", nil)
			require.NoError(t, err)

			// Act
			resp, err := hc.Do(req)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			assert.Equal(t, tt.wantStatus, resp.StatusCode)
		})
	}
}
