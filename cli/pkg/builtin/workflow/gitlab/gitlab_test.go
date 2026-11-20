package gitlab

import (
	"context"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// methodKey marks the ctx a stub receives, so the test can tell it hands that ctx back.
type methodKey struct{}

// callStub calls the method of v named by m with ctx and zero values, and returns
// its results.
func callStub(ctx context.Context, v reflect.Value, m reflect.Method) []reflect.Value {
	args := []reflect.Value{reflect.ValueOf(ctx)}
	for i := 1; i < m.Type.NumIn(); i++ {
		args = append(args, reflect.Zero(m.Type.In(i)))
	}
	return v.MethodByName(m.Name).Call(args)
}

func TestGitlabAPIAnswersNotImplemented(t *testing.T) {
	positive := func(api workflow.GitProvider) any { return api }
	tests := []struct {
		name  string
		iface reflect.Type
		form  func(workflow.GitProvider) any
	}{
		{"GitAPI", reflect.TypeFor[workflow.GitAPI](), positive},
		{"WorkflowAPI", reflect.TypeFor[workflow.WorkflowAPI](), positive},
		{"NegatedWorkflowAPI", reflect.TypeFor[workflow.NegatedWorkflowAPI](), func(api workflow.GitProvider) any { return api.Not() }},
	}
	for _, tt := range tests {
		for m := range tt.iface.Methods() {
			if m.Name == "Not" {
				continue
			}
			t.Run(tt.name+"."+m.Name, func(t *testing.T) {
				// Arrange
				// No expectations are set, so a stub that calls GitLab fails the test.
				var api workflow.GitProvider = New(gltest.NewTestClient(t).Client)
				ctx := context.WithValue(t.Context(), methodKey{}, m.Name)

				// Act
				out := callStub(ctx, reflect.ValueOf(tt.form(api)), m)

				// Assert
				require.NotEmpty(t, out)
				assert.ErrorIs(t, out[len(out)-1].Interface().(error), ErrNotImplemented)
				if len(out) == 2 {
					assert.Equal(t, ctx, out[0].Interface())
				}
			})
		}
	}
}

func TestGitlabAPINot(t *testing.T) {
	positive := New(gltest.NewTestClient(t).Client)
	negated := positive.Not().(*GitlabAPI)
	tests := []struct {
		name     string
		api      *GitlabAPI
		wantSelf bool
	}{
		{"a positive value returns a negated copy", positive, false},
		{"a negated value returns itself", negated, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api := tt.api

			// Act
			got := api.Not()

			// Assert
			n, ok := got.(*GitlabAPI)
			require.True(t, ok, "Not returned %T", got)
			assert.True(t, n.isDenyStatementDefined)
			assert.Same(t, api.client, n.client)
			assert.Same(t, api.state, n.state)
			assert.Equal(t, tt.wantSelf, api == n)
		})
	}
}

func TestGitlabAPINotLeavesThePositiveForm(t *testing.T) {
	// Arrange
	api := New(gltest.NewTestClient(t).Client)

	// Act
	_ = api.Not()

	// Assert
	assert.False(t, api.isDenyStatementDefined)
}

func TestNewGivesEachValueItsOwnState(t *testing.T) {
	// Arrange
	client := gltest.NewTestClient(t).Client

	// Act
	a, b := New(client), New(client)

	// Assert
	require.NotNil(t, a.state)
	assert.NotSame(t, a.state, b.state)
}

func TestGitlabAPINotSharesWhatTheStateRecords(t *testing.T) {
	// Arrange
	api := New(gltest.NewTestClient(t).Client)
	negated := api.Not().(*GitlabAPI)

	// Act
	negated.state.withResource(branch)

	// Assert
	assert.Equal(t, []Resource{branch}, api.state.Resources())
}
