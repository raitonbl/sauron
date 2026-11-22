package service

import (
	"context"
	"fmt"
	"io"

	"github.com/cucumber/godog"
	"github.com/spf13/afero"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/cli/internal/integration"
)

// defaultExecutorImplementation runs batches on godog. initializer binds each scenario's steps; the run's
// decorators wrap it with recording, skipping, logging and the deadline.
type defaultExecutorImplementation struct {
	logger      *zap.Logger
	initializer integration.Initializer
}

// newExecutor returns the godog-based executor, whose scenarios initializer binds.
func newExecutor(logger *zap.Logger, initializer integration.Initializer) executor {
	return &defaultExecutorImplementation{logger: logger.Named("executor"), initializer: initializer}
}

func (e *defaultExecutorImplementation) Execute(ctx context.Context, b batch) (*report, error) {
	run := newRun(b)
	for _, scenario := range run.stepless {
		run.recordStepless(scenario)
	}
	if run.expected == 0 {
		return run.report(), nil
	}
	suite := godog.TestSuite{
		Name:                "sauron",
		ScenarioInitializer: decorate(e.initializer, run.recording, skipping(ctx), run.logging, deadline(b.Timeout)),
		Options: &godog.Options{
			DefaultContext:  ctx,
			Strict:          true,
			Format:          "progress",
			Output:          io.Discard,
			FeatureContents: run.features,
			Concurrency:     1,
			// godog reads ./features when it has nothing else; it never should.
			FS: afero.NewIOFS(afero.NewMemMapFs()),
		},
	}

	status := suite.Run()
	telemetry.WithTrace(ctx, e.logger).Debug(
		"batch finished",
		zap.Int("features", len(run.features)),
		zap.Int("scenarios", len(run.results)),
		zap.Int("godog.status", status),
	)

	if ran := len(run.results) - len(run.stepless); ran != run.expected {
		return nil, fmt.Errorf("executor: godog ran %d of %d scenarios (status %d)", ran, run.expected, status)
	}

	return run.report(), nil
}
