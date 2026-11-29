package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

func TestScenarioFile(t *testing.T) {
	started, _ := runEvents(t)
	tests := []struct {
		name       string
		view       viewArrangement
		scenarioID string
		write      *string
		wantLines  []string
		wantKind   ErrorKind
		wantReason string
	}{
		{name: "the lines of the file", view: expectView, scenarioID: testScenarioA, write: new("one\ntwo\n{\"half"), wantLines: []string{"one", "two"}},
		{name: "a missing file has no lines", view: expectView, scenarioID: testScenarioA, wantLines: []string{}},
		{name: "unknown execution", view: expectNoExecution, scenarioID: testScenarioA, wantKind: ErrorKindNotFound, wantReason: "no such execution"},
		{name: "unknown scenario", view: expectView, scenarioID: unknownID, wantKind: ErrorKindNotFound, wantReason: "no such scenario"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			reportDirectory := t.TempDir()
			writeScenarioFile(t, reportDirectory, testScenarioADir, "logs.jsonl", tt.write)
			executions := &servicemock.MockBasedExecutionService{}
			tt.view(executions, testExecutionID, viewedSnapshot(reportDirectory), started)

			// Act
			lines, state, err := scenarioFile(executions, testExecutionID, tt.scenarioID, "logs.jsonl")

			// Assert
			assertOnlyViewed(t, executions, 1)
			if tt.wantKind != 0 {
				_, reason, _ := refusal(t, err, tt.wantKind)
				assert.Equal(t, tt.wantReason, reason)
				return
			}
			require.NoError(t, err)
			got := make([]string, 0, len(lines))
			for _, line := range lines {
				got = append(got, string(line))
			}
			assert.Equal(t, tt.wantLines, got)
			assert.Equal(t, testScenarioA, state.Scenario.Id)
		})
	}
	t.Run("the state is a copy", func(t *testing.T) {
		// Arrange
		executions := &servicemock.MockBasedExecutionService{}
		expectView(executions, testExecutionID, viewedSnapshot(t.TempDir()), append([]service.Event{started}, scenarioWithTwoSteps(t)...)...)
		_, s, err := scenarioFile(executions, testExecutionID, testScenarioA, "logs.jsonl")
		require.NoError(t, err)
		require.NotEmpty(t, s.Steps)
		want := s.Steps[0].Text

		// Act
		s.Steps[0].Text = "changed"
		_, again, err := scenarioFile(executions, testExecutionID, testScenarioA, "logs.jsonl")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, want, again.Steps[0].Text)
	})
}
