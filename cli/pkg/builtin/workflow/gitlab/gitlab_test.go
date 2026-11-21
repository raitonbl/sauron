package gitlab

import (
	"testing"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"
)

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
