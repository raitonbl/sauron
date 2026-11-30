package usecase

import (
	"bufio"
	"bytes"
	"context"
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

// scenarioFile calls yield with each complete line of name in the scenario's report folder, read
// after the View returned, and returns a copy of the scenario's state.
func scenarioFile(ctx context.Context, executions service.ExecutionService, executionID, scenarioID, name string, yield func(line []byte)) (service.ScenarioState, error) {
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
		return service.ScenarioState{}, schedulerError(executionID, err)
	}
	if !found {
		return service.ScenarioState{}, notFound("scenario", scenarioID)
	}
	if err := eachCompleteLine(ctx, filepath.Join(dir, name), yield); err != nil {
		return service.ScenarioState{}, fmt.Errorf("read scenario: %w", err)
	}
	return scenario, nil
}

// eachCompleteLine skips a last line still being written; a missing file has none. It checks ctx
// before each line. A Scanner is not used because it limits a line's length. The line passed to
// yield is reused for the next one, so yield must not keep it.
func eachCompleteLine(ctx context.Context, path string, yield func(line []byte)) error {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open %s: %w", filepath.Base(path), err)
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReader(f)
	var buf []byte
	for {
		buf = buf[:0]
		chunk, err := r.ReadSlice('\n')
		for errors.Is(err, bufio.ErrBufferFull) {
			buf = append(buf, chunk...)
			chunk, err = r.ReadSlice('\n')
		}
		buf = append(buf, chunk...)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("read %s: %w", filepath.Base(path), err)
		}
		yield(bytes.TrimRight(buf, "\r\n"))
	}
}
