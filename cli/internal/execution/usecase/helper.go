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

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

func utc(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return t.UTC()
}

// The file is read after View returned; the state returned is a copy.
func eachScenarioReportLine(ctx context.Context, executions service.ExecutionService, executionID, scenarioID, name string, yield func(line []byte)) (model.ScenarioState, error) {
	var (
		scenario model.ScenarioState
		dir      string
		found    bool
	)
	err := executions.View(executionID, func(snapshot model.ExecutionSnapshot, run *model.RunState) {
		s := run.Scenario(scenarioID)
		if s == nil {
			return
		}
		scenario, found = *s, true
		scenario.Steps = slices.Clone(s.Steps)
		dir = filepath.Join(snapshot.ReportDirectory, filepath.FromSlash(s.Directory))
	})
	if err != nil {
		return model.ScenarioState{}, executionErrorOf(executionID, err)
	}
	if !found {
		return model.ScenarioState{}, appusecase.NotFound("scenario", scenarioID)
	}
	if err := eachCompleteLine(ctx, filepath.Join(dir, name), yield); err != nil {
		return model.ScenarioState{}, fmt.Errorf("read scenario: %w", err)
	}
	return scenario, nil
}

// A last line still being written is skipped; a missing file has none. No Scanner: it limits a line's length.
// yield must not keep the line: its buffer is reused for the next one.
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

func invalidStateFilter(reason string) *appusecase.Error {
	return invalidRequest(reason, []appusecase.FieldError{{Field: "state", Code: appusecase.CodeInvalidRequest, Reason: "not a state"}}, nil)
}
