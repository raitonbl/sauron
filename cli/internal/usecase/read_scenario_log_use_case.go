package usecase

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type ReadScenarioLogRequest struct {
	ExecutionID string
	ScenarioID  string
	PageRequest
}

type LogEntry struct {
	Time    time.Time      `json:"time,omitzero"`
	Level   string         `json:"level,omitempty"`
	Message string         `json:"message,omitempty"`
	Field   map[string]any `json:"field,omitempty"`
}

// ReadScenarioLogResult leaves EventID empty: a log is not state.
type ReadScenarioLogResult = Page[LogEntry]

type readScenarioLogUseCase struct {
	executions service.ExecutionService
}

func newReadScenarioLogUseCase(executions service.ExecutionService) UseCase[ReadScenarioLogRequest, *ReadScenarioLogResult] {
	return &readScenarioLogUseCase{executions: executions}
}

func (u *readScenarioLogUseCase) Execute(_ context.Context, req ReadScenarioLogRequest) (*ReadScenarioLogResult, error) {
	lines, _, err := scenarioFile(u.executions, req.ExecutionID, req.ScenarioID, "logs.jsonl")
	if err != nil {
		return nil, err
	}
	p := newPage(lines, req.PageRequest, "")
	items := make([]LogEntry, 0, len(p.Items))
	for _, line := range p.Items {
		items = append(items, u.logEntryOf(line))
	}
	return &ReadScenarioLogResult{Items: items, Total: p.Total}, nil
}

// logEntryOf keeps a line that is not a JSON object as its message, so offsets never shift.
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
