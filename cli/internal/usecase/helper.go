package usecase

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/raitonbl/sauron/cli/internal/service"
)

func utc(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return t.UTC()
}

// scenarioFile reads name in the scenario's report folder, after the View returned. The state is a copy.
func scenarioFile(executions service.ExecutionService, executionID, scenarioID, name string) ([][]byte, service.ScenarioState, error) {
	var (
		scenario service.ScenarioState
		dir      string
		found    bool
	)
	err := executions.View(executionID, func(snapshot service.ExecutionSnapshot, run *service.RunState) {
		s := run.Scenario(scenarioID)
		if s == nil {
			return
		}
		scenario, found = *s, true
		scenario.Steps = slices.Clone(s.Steps)
		dir = filepath.Join(snapshot.ReportDirectory, filepath.FromSlash(s.Directory))
	})
	if err != nil {
		return nil, service.ScenarioState{}, schedulerError(executionID, err)
	}
	if !found {
		return nil, service.ScenarioState{}, notFound("scenario", scenarioID)
	}
	lines, err := readCompleteLines(filepath.Join(dir, name))
	if err != nil {
		return nil, service.ScenarioState{}, fmt.Errorf("read scenario: %w", err)
	}
	return lines, scenario, nil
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
