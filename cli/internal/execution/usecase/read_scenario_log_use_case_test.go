package usecase

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

func ecsLine(s int, message string) string {
	return fmt.Sprintf(`{"@timestamp":"2026-11-28T10:00:%02dZ","log.level":"info","message":%q,"http.request.method":"GET","n":%d}`+"\n", s, message, s)
}

func ecsLines(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString(ecsLine(i, fmt.Sprintf("line %d", i)))
	}
	return b.String()
}

func logMessages(items []LogEntry) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Message)
	}
	return out
}

func TestReadScenarioLogUseCase(t *testing.T) {
	long := strings.Repeat("x", 100000)
	firstThousand := make([]string, 0, 1000)
	for i := 1; i <= 1000; i++ {
		firstThousand = append(firstThousand, fmt.Sprintf("line %d", i))
	}
	tests := []struct {
		name         string
		view         viewArrangement
		file         *string
		directory    string
		scenarioID   string
		ctx          func(t *testing.T) context.Context
		assertErr    func(t *testing.T, err error)
		offset       int
		limit        int
		wantMessages []string
		wantTotal    int
		assert       func(t *testing.T, items []LogEntry)
	}{
		{name: "no file", ctx: (*testing.T).Context, assertErr: noError, view: expectView, wantMessages: []string{}},
		{
			name:         "three lines",
			ctx:          (*testing.T).Context,
			assertErr:    noError,
			view:         expectView,
			file:         new(ecsLine(1, "http request") + ecsLine(2, "line 2") + ecsLine(3, "line 3")),
			wantMessages: []string{"http request", "line 2", "line 3"},
			wantTotal:    3,
			assert: func(t *testing.T, items []LogEntry) {
				first := items[0]
				assert.Equal(t, time.Date(2026, 11, 28, 10, 0, 1, 0, time.UTC), first.Time)
				assert.Equal(t, time.UTC, first.Time.Location())
				assert.Equal(t, "INFO", first.Level)
				assert.Equal(t, "GET", first.Field["http.request.method"])
				for _, key := range []string{"@timestamp", "log.level", "message"} {
					assert.NotContains(t, first.Field, key)
				}
				data, err := json.Marshal(first)
				require.NoError(t, err)
				assert.JSONEq(t, `{"time":"2026-11-28T10:00:01Z","level":"INFO","message":"http request","field":{"http.request.method":"GET","n":1}}`, string(data))
			},
		},
		{name: "offset and limit", ctx: (*testing.T).Context, assertErr: noError, view: expectView, file: new(ecsLines(5)), offset: 1, limit: 2, wantMessages: []string{"line 2", "line 3"}, wantTotal: 5},
		{name: "no limit is a page of 1000", ctx: (*testing.T).Context, assertErr: noError, view: expectView, file: new(ecsLines(1001)), wantMessages: firstThousand, wantTotal: 1001},
		{name: "a limit of 10000", ctx: (*testing.T).Context, assertErr: noError, view: expectView, file: new(ecsLines(3)), limit: 10000, wantMessages: []string{"line 1", "line 2", "line 3"}, wantTotal: 3},
		{name: "offset past the end", ctx: (*testing.T).Context, assertErr: noError, view: expectView, file: new(ecsLines(3)), offset: 9, wantMessages: []string{}, wantTotal: 3},
		{name: "half-written last line", ctx: (*testing.T).Context, assertErr: noError, view: expectView, file: new(ecsLines(2) + `{"@timestamp":"20`), wantMessages: []string{"line 1", "line 2"}, wantTotal: 2},
		{
			name:         "a line over 64 KiB",
			ctx:          (*testing.T).Context,
			assertErr:    noError,
			view:         expectView,
			file:         new(fmt.Sprintf(`{"message":%q}`+"\n", long)),
			wantMessages: []string{long},
			wantTotal:    1,
		},
		{
			name:         "not JSON",
			ctx:          (*testing.T).Context,
			assertErr:    noError,
			view:         expectView,
			file:         new("plain text\n"),
			wantMessages: []string{"plain text"},
			wantTotal:    1,
			assert: func(t *testing.T, items []LogEntry) {
				assert.Empty(t, items[0].Level)
				assert.Zero(t, items[0].Time)
				assert.Nil(t, items[0].Field)
			},
		},
		{
			name:         "the scenario's own directory",
			ctx:          (*testing.T).Context,
			assertErr:    noError,
			view:         expectView,
			file:         new(ecsLines(1)),
			directory:    "deploy/merge-request-pipelines",
			wantMessages: []string{"line 1"},
			wantTotal:    1,
		},
		{name: "a negative offset pages from the first line", ctx: (*testing.T).Context, assertErr: noError, view: expectView, file: new(ecsLines(5)), offset: -1, limit: 2, wantMessages: []string{"line 1", "line 2"}, wantTotal: 5},
		{name: "a cancelled context", view: expectView, file: new(ecsLines(3)), ctx: cancelledContext, assertErr: isError(context.Canceled)},
		{name: "unknown execution", ctx: (*testing.T).Context, view: expectNoExecution, assertErr: refusedBecause(appusecase.ErrorKindNotFound, "no such execution")},
		{name: "unknown scenario", ctx: (*testing.T).Context, view: expectView, scenarioID: unknownID, assertErr: refusedBecause(appusecase.ErrorKindNotFound, "no such scenario")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			started, _ := startedRunOfTwoScenarios(t)
			started.Scenarios[0].Directory = cmp.Or(tt.directory, testScenarioADir)
			reportDirectory := t.TempDir()
			writeScenarioFile(t, reportDirectory, started.Scenarios[0].Directory, "logs.jsonl", tt.file)
			executions := &servicemock.MockBasedExecutionService{}
			tt.view(executions, testExecutionID, viewedSnapshot(reportDirectory), started)
			req := ReadScenarioLogRequest{
				ExecutionID: testExecutionID,
				ScenarioID:  cmp.Or(tt.scenarioID, testScenarioA),
				Offset:      tt.offset, Limit: tt.limit,
			}
			uc := newReadScenarioLogUseCase(executions)

			// Act
			got, err := uc.Execute(tt.ctx(t), req)

			// Assert
			assertOnlyViewed(t, executions, 1)
			tt.assertErr(t, err)
			if err != nil {
				return
			}
			require.NotNil(t, got.Items)
			assert.Equal(t, tt.wantMessages, logMessages(got.Items))
			assert.Equal(t, tt.wantTotal, got.Total)
			assert.Empty(t, got.EventID)
			if tt.assert != nil {
				tt.assert(t, got.Items)
			}
		})
	}
}

func TestReadScenarioLogUseCaseRefusesALimitAbove10000(t *testing.T) {
	// Arrange
	executions := &servicemock.MockBasedExecutionService{}
	uc := newReadScenarioLogUseCase(executions)

	// Act
	got, err := uc.Execute(t.Context(), ReadScenarioLogRequest{ExecutionID: testExecutionID, ScenarioID: testScenarioA, PageRequest: appusecase.PageRequest{Limit: 10001}})

	// Assert
	assert.Nil(t, got)
	refusal := requireRefusal(t, err, appusecase.ErrorKindInvalid)
	assert.Equal(t, appusecase.CodeInvalidRequest, refusal.Code)
	assert.Equal(t, []appusecase.FieldError{appusecase.InvalidField("limit", "must be at most 10000")}, refusal.Detail)
	executions.AssertNotCalled(t, "View", mock.Anything, mock.Anything)
}
