package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/cucumber/godog"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/cli/internal/integration"
)

type godogExecutor struct {
	logger      *zap.Logger
	initializer integration.Initializer
}

func newExecutor(logger *zap.Logger, initializer integration.Initializer) executor {
	return &godogExecutor{logger: logger.Named("executor"), initializer: initializer}
}

func (e *godogExecutor) Execute(ctx context.Context, b batch) (_ *report, err error) {
	run := newRun(b)
	for _, scenario := range run.stepless {
		run.recordStepless(scenario)
	}
	if run.expected == 0 {
		return run.report(), nil
	}

	// The batch's folder, named after its feature file, holds its scenarios' folders; the
	// random suffix keeps every batch, and every attempt at one, in a folder of its own.
	dir, err := os.MkdirTemp(b.Root, featureName(b.Feature.Source.Path)+"-*")
	if err != nil {
		return nil, fmt.Errorf("executor: feature dir: %w", err)
	}
	defer func() {
		if rmErr := os.RemoveAll(dir); rmErr != nil {
			err = errors.Join(err, fmt.Errorf("executor: remove feature dir: %w", rmErr))
		}
	}()

	feature := integration.Feature{Path: b.Feature.Source.Path, Dir: dir}
	initializer := decorate(e.initializer, run.recording, skipping(ctx), run.logging, deadline(b.Timeout))
	suite := godog.TestSuite{
		Name:                "sauron",
		ScenarioInitializer: func(sc *godog.ScenarioContext) { initializer(feature, sc) },
		Options: &godog.Options{
			DefaultContext:  ctx,
			Strict:          true,
			Format:          "progress",
			Output:          io.Discard,
			FeatureContents: run.features,
			Concurrency:     1,
			// godog reads ./features when it has nothing else; it never should.
			FS: emptyFS{},
		},
	}

	status := suite.Run()
	telemetry.WithTrace(ctx, e.logger).Debug(
		"batch finished",
		zap.Int("scenarios", len(run.results)),
		zap.Int("godog.status", status),
	)

	if ran := len(run.results) - len(run.stepless); ran != run.expected {
		return nil, fmt.Errorf("executor: godog ran %d of %d scenarios (status %d)", ran, run.expected, status)
	}

	return run.report(), nil
}

func featureName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

type emptyFS struct{}

func (emptyFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}
