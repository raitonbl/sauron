package usecase

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type ReadScenarioLogRequest struct {
	ExecutionID string
	ScenarioID  string
	Offset      int
	Limit       int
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
	registry *executionRegistry
}

func NewReadScenarioLogUseCase(registry *executionRegistry) UseCase[ReadScenarioLogRequest, *ReadScenarioLogResult] {
	return &readScenarioLogUseCase{registry: registry}
}

func (u *readScenarioLogUseCase) Execute(_ context.Context, req ReadScenarioLogRequest) (*ReadScenarioLogResult, error) {
	e, err := u.registry.find(req.ExecutionID)
	if err != nil {
		return nil, err
	}
	dir, _, err := e.scenarioDirectory(req.ScenarioID)
	if err != nil {
		return nil, err
	}
	lines, err := readCompleteLines(filepath.Join(dir, "logs.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("read scenario log: %w", err)
	}
	page := paginate(lines, req.Offset, req.Limit)
	items := make([]LogEntry, 0, len(page))
	for _, line := range page {
		items = append(items, logEntryOf(line))
	}
	return &ReadScenarioLogResult{Items: items, Total: len(lines)}, nil
}

// readCompleteLines skips a last line still being written; a missing file has no lines. A Scanner
// is not used because it limits a line's length.
func readCompleteLines(path string) ([][]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", filepath.Base(path), err)
	}
	defer func() { _ = f.Close() }()
	var lines [][]byte
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			return lines, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", filepath.Base(path), err)
		}
		lines = append(lines, bytes.TrimRight(line, "\r\n"))
	}
}

// logEntryOf keeps a line that is not a JSON object as its message, so offsets never shift.
func logEntryOf(line []byte) LogEntry {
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
