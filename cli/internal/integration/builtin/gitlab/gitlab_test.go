package gitlab

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"

	"github.com/delfimarime/hecate/cli/internal/integration/state"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
)

var testProject = &gl.Project{ID: 7, PathWithNamespace: "group/x", DefaultBranch: "main"}

const testPipeline int64 = 901

// newRepository returns a Repository whose scenario named testProject and has run no
// action yet, and the mocks behind it.
func newRepository(t *testing.T) (*Repository, *gltest.TestClient) {
	tc := gltest.NewTestClient(t)
	api := NewRepository(tc.Client, openState(t))
	api.state.project = testProject
	return api, tc
}

// newEngine returns a CI whose scenario named testProject and has no workflow yet, and
// the mocks behind it.
func newEngine(t *testing.T) (*CI, *gltest.TestClient) {
	tc := gltest.NewTestClient(t)
	api := NewCI(tc.Client, openState(t))
	api.state.project = testProject
	return api, tc
}

// newWorkflowEngine returns an Engine whose scenario named testProject and created
// testPipeline, and the mocks behind it.
func newWorkflowEngine(t *testing.T) (*CI, *gltest.TestClient) {
	api, tc := newEngine(t)
	require.NoError(t, api.Started(testPipeline, "", ""))
	api.state.resources = nil // as if an earlier test step had created it
	return api, tc
}

// pipelineOf returns the pipeline the engine's expectations refer to, which it must
// know.
func pipelineOf(t *testing.T, api *CI) int64 {
	t.Helper()
	id, known := api.Known()
	require.True(t, known, "the engine knows its pipeline")
	return id
}

// recordRef records ref in the engine's shared state, as a repository does.
func recordRef(t *testing.T, api *CI, ref plugin.GitRef) {
	t.Helper()
	require.NoError(t, api.shared.WithGitRef(ref))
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

func TestContracts(t *testing.T) {
	// Arrange
	client := gltest.NewTestClient(t).Client

	// Act
	r, c := NewRepository(client, openState(t)), NewCI(client, openState(t))

	// Assert
	assert.Implements(t, (*workflow.Repository)(nil), r)
	assert.NotImplements(t, (*workflow.GitEngine)(nil), r, "a repository alone has no CI")
	assert.Implements(t, (*workflow.GitEngine)(nil), c)
	assert.Implements(t, (*workflow.NegatedGitEngine)(nil), c.NotGit())
}

func TestCINegatedSharesTheRepository(t *testing.T) {
	// Arrange
	c := NewCI(gltest.NewTestClient(t).Client, openState(t))

	// Act
	n := c.negated()

	// Assert
	assert.Same(t, c.Repository, n.Repository)
	assert.False(t, c.IsNegated())
	assert.True(t, n.IsNegated())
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

func TestEngineNegated(t *testing.T) {
	positive := NewCI(gltest.NewTestClient(t).Client, openState(t))
	tests := []struct {
		name   string
		negate func(*CI) any
	}{
		{"Not", func(e *CI) any { return e.Not() }},
		{"NotGit", func(e *CI) any { return e.NotGit() }},
		{"Not of a negated value", func(e *CI) any { return e.negated().Not() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api := positive

			// Act
			got := tt.negate(api)

			// Assert
			n, ok := got.(*CI)
			require.True(t, ok, "returned %T", got)
			assert.True(t, n.IsNegated())
			assert.Same(t, api.client, n.client)
			assert.Same(t, api.state, n.state)
			assert.False(t, api.IsNegated(), "the positive form is left as it is")
		})
	}
}

func TestEngineNegatedOfANegatedValueIsItself(t *testing.T) {
	// Arrange
	negated := NewCI(gltest.NewTestClient(t).Client, openState(t)).negated()

	// Act
	got := negated.negated()

	// Assert
	assert.Same(t, negated, got)
}

func TestEngineNegatedSharesWhatTheStateRecords(t *testing.T) {
	// Arrange
	api := NewCI(gltest.NewTestClient(t).Client, openState(t))
	negated := api.negated()

	// Act
	negated.state.withResource(branch)

	// Assert
	assert.Equal(t, []Resource{branch}, api.state.Resources())
}

// openState returns a scenario's State, open as while a step runs.
func openState(t *testing.T) *state.State {
	t.Helper()
	s := state.New()
	require.NoError(t, s.Open())
	return s
}
