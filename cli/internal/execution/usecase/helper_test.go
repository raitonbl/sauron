package usecase

import (
	"context"
	"strings"
	"testing"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

func noError(t *testing.T, err error) {
	t.Helper()
	require.NoError(t, err)
}

func isError(target error) func(*testing.T, error) {
	return func(t *testing.T, err error) {
		t.Helper()
		require.ErrorIs(t, err, target)
	}
}

func refusedAs(kind appusecase.ErrorKind) func(*testing.T, error) {
	return func(t *testing.T, err error) {
		t.Helper()
		requireRefusal(t, err, kind)
	}
}

func refusedBecause(kind appusecase.ErrorKind, reason string) func(*testing.T, error) {
	return func(t *testing.T, err error) {
		t.Helper()
		assert.Equal(t, reason, requireRefusal(t, err, kind).Reason)
	}
}

func TestEachScenarioReportLine(t *testing.T) {
	started, _ := startedRunOfTwoScenarios(t)
	tests := []struct {
		name       string
		view       viewArrangement
		scenarioID string
		write      *string
		wantLines  []string
		ctx        func(t *testing.T) context.Context
		assertErr  func(t *testing.T, err error)
	}{
		{name: "the lines of the file", ctx: (*testing.T).Context, assertErr: noError, view: expectView, scenarioID: testScenarioA, write: new("one\ntwo\n{\"half"), wantLines: []string{"one", "two"}},
		{name: "a line longer than the read buffer is whole", ctx: (*testing.T).Context, assertErr: noError, view: expectView, scenarioID: testScenarioA, write: new(strings.Repeat("a", 10000) + "\r\nb\n" + strings.Repeat("c", 5000)), wantLines: []string{strings.Repeat("a", 10000), "b"}},
		{name: "a missing file has no lines", ctx: (*testing.T).Context, assertErr: noError, view: expectView, scenarioID: testScenarioA, wantLines: []string{}},
		{name: "a cancelled context reads no line", view: expectView, scenarioID: testScenarioA, write: new("one\ntwo\n"), ctx: cancelledContext, wantLines: []string{}, assertErr: isError(context.Canceled)},
		{name: "unknown execution", ctx: (*testing.T).Context, view: expectNoExecution, scenarioID: testScenarioA, wantLines: []string{}, assertErr: refusedBecause(appusecase.ErrorKindNotFound, "no such execution")},
		{name: "unknown scenario", ctx: (*testing.T).Context, view: expectView, scenarioID: unknownID, wantLines: []string{}, assertErr: refusedBecause(appusecase.ErrorKindNotFound, "no such scenario")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			reportDirectory := t.TempDir()
			writeScenarioFile(t, reportDirectory, testScenarioADir, "logs.jsonl", tt.write)
			executions := &servicemock.MockBasedExecutionService{}
			tt.view(executions, testExecutionID, viewedSnapshot(reportDirectory), started)

			// Act
			got := []string{}
			state, err := eachScenarioReportLine(tt.ctx(t), executions, testExecutionID, tt.scenarioID, "logs.jsonl", func(line []byte) { got = append(got, string(line)) })

			// Assert
			assertOnlyViewed(t, executions, 1)
			tt.assertErr(t, err)
			assert.Equal(t, tt.wantLines, got)
			if err != nil {
				return
			}
			assert.Equal(t, testScenarioA, state.Pickle.Id)
		})
	}
	t.Run("the state is a copy", func(t *testing.T) {
		// Arrange
		executions := &servicemock.MockBasedExecutionService{}
		expectView(executions, testExecutionID, viewedSnapshot(t.TempDir()), append([]model.Event{started}, scenarioWithTwoSteps(t)...)...)
		s, err := eachScenarioReportLine(t.Context(), executions, testExecutionID, testScenarioA, "logs.jsonl", func([]byte) {})
		require.NoError(t, err)
		require.NotEmpty(t, s.Steps)
		want := s.Steps[0].Text

		// Act
		s.Steps[0].Text = "changed"
		again, err := eachScenarioReportLine(t.Context(), executions, testExecutionID, testScenarioA, "logs.jsonl", func([]byte) {})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, want, again.Steps[0].Text)
	})
}
