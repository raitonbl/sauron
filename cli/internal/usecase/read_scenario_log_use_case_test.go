package usecase

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

// registryWithScenarioLog has one running execution; file, when given, is scenario A's logs.jsonl.
func registryWithScenarioLog(t *testing.T, file *string) (*executionRegistry, string) {
	t.Helper()
	r, l := startedRegistry(t)
	e := createRunning(t, r, l, "First")
	dir, _, err := e.scenarioDirectory(testScenarioA)
	require.NoError(t, err)
	if file != nil {
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "logs.jsonl"), []byte(*file), 0o644))
	}
	return r, e.view.ID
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
	tests := []struct {
		name         string
		file         *string
		executionID  string
		scenarioID   string
		offset       int
		limit        int
		wantMessages []string
		wantTotal    int
		wantKind     ErrorKind
		wantReason   string
		assert       func(t *testing.T, items []LogEntry)
	}{
		{name: "no file", wantMessages: []string{}},
		{
			name:         "three lines",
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
		{name: "offset and limit", file: new(ecsLines(5)), offset: 1, limit: 2, wantMessages: []string{"line 2", "line 3"}, wantTotal: 5},
		{name: "offset past the end", file: new(ecsLines(3)), offset: 9, wantMessages: []string{}, wantTotal: 3},
		{name: "half-written last line", file: new(ecsLines(2) + `{"@timestamp":"20`), wantMessages: []string{"line 1", "line 2"}, wantTotal: 2},
		{
			name:         "a line over 64 KiB",
			file:         new(fmt.Sprintf(`{"message":%q}`+"\n", long)),
			wantMessages: []string{long},
			wantTotal:    1,
		},
		{
			name:         "not JSON",
			file:         new("plain text\n"),
			wantMessages: []string{"plain text"},
			wantTotal:    1,
			assert: func(t *testing.T, items []LogEntry) {
				assert.Empty(t, items[0].Level)
				assert.Zero(t, items[0].Time)
				assert.Nil(t, items[0].Field)
			},
		},
		{name: "unknown execution", executionID: "01ARZ3NDEKTSV4RRFFQ69G5FAV", wantKind: ErrorKindNotFound, wantReason: "no such execution"},
		{name: "unknown scenario", scenarioID: "01ARZ3NDEKTSV4RRFFQ69G5FAV", wantKind: ErrorKindNotFound, wantReason: "no such scenario"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, executionID := registryWithScenarioLog(t, tt.file)
			req := ReadScenarioLogRequest{
				ExecutionID: cmp.Or(tt.executionID, executionID),
				ScenarioID:  cmp.Or(tt.scenarioID, testScenarioA),
				Offset:      tt.offset,
				Limit:       tt.limit,
			}
			uc := NewReadScenarioLogUseCase(r)

			// Act
			got, err := uc.Execute(t.Context(), req)

			// Assert
			if tt.wantKind != 0 {
				_, reason, _ := refusal(t, err, tt.wantKind)
				assert.Equal(t, tt.wantReason, reason)
				return
			}
			require.NoError(t, err)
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
