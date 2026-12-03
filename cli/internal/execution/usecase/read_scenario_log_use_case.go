package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// A log can hold millions of lines and a page is held in memory, so a page is never the whole file; the default is the
// web app's page.
const (
	defaultLogLimit = 1000
	maxLogLimit     = 10000
)

type ReadScenarioLogRequest struct {
	ExecutionID string
	ScenarioID  string
	appusecase.PageRequest
}

type LogEntry struct {
	Time    time.Time      `json:"time,omitzero"`
	Level   string         `json:"level,omitempty"`
	Message string         `json:"message,omitempty"`
	Field   map[string]any `json:"field,omitempty"`
}

// Leaves EventID empty: a log is not state.
type ReadScenarioLogResult = appusecase.Page[LogEntry]

type readScenarioLogUseCase struct {
	executions service.ExecutionService
}

func newReadScenarioLogUseCase(executions service.ExecutionService) appusecase.UseCase[ReadScenarioLogRequest, *ReadScenarioLogResult] {
	return &readScenarioLogUseCase{executions: executions}
}

func (u *readScenarioLogUseCase) Execute(ctx context.Context, req ReadScenarioLogRequest) (*ReadScenarioLogResult, error) {
	if req.Limit > maxLogLimit {
		return nil, appusecase.InvalidRequest("the log cannot be read", []appusecase.FieldError{appusecase.InvalidField("limit", fmt.Sprintf("must be at most %d", maxLogLimit))})
	}
	limit := req.Limit
	if limit <= 0 {
		limit = defaultLogLimit
	}
	start := max(req.Offset, 0)
	items := []LogEntry{}
	total := 0
	_, err := eachScenarioReportLine(ctx, u.executions, req.ExecutionID, req.ScenarioID, "logs.jsonl", func(line []byte) {
		if total >= start && total < start+limit {
			items = append(items, u.logEntryOf(line))
		}
		total++
	})
	if err != nil {
		return nil, err
	}
	return &ReadScenarioLogResult{Items: items, Total: total}, nil
}

// Keeps a line that is not a JSON object as its message, so offsets never shift.
func (u *readScenarioLogUseCase) logEntryOf(line []byte) LogEntry {
	var fields map[string]any
	if err := json.Unmarshal(line, &fields); err != nil || fields == nil {
		return LogEntry{Message: string(line)}
	}
	var entry LogEntry
	if s, ok := fields["@timestamp"].(string); ok {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			entry.Time = t.UTC()
			delete(fields, "@timestamp")
		}
	}
	if s, ok := fields["log.level"].(string); ok {
		entry.Level = strings.ToUpper(s)
		delete(fields, "log.level")
	}
	if s, ok := fields["message"].(string); ok {
		entry.Message = s
		delete(fields, "message")
	}
	if len(fields) > 0 {
		entry.Field = fields
	}
	return entry
}
