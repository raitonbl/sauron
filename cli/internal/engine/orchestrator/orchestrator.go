package orchestrator

import (
	"context"
	"fmt"

	"github.com/spf13/afero"
	"go.opentelemetry.io/otel/trace"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/engine/executor"
	"github.com/delfimarime/hecate/cli/internal/engine/language"
)

type orchestrator struct {
	fs        afero.Fs
	discovery Discovery
	executor  executor.Executor
	cfg       config.Configuration
	tp        trace.TracerProvider
}

// New returns the Orchestrator that finds units with discovery, reads their feature
// files from fs and runs them on the executor, as the configuration's execution
// settings say.
func New(fs afero.Fs, discovery Discovery, exec executor.Executor, cfg config.Configuration, tp trace.TracerProvider) Orchestrator {
	return &orchestrator{fs: fs, discovery: discovery, executor: exec, cfg: cfg, tp: tp}
}

func (o *orchestrator) Run(ctx context.Context, plan Plan) (*Result, error) {
	units, err := o.discovery.Discover(ctx, plan.Paths)
	if err != nil {
		return nil, fmt.Errorf("orchestrator: %w", err)
	}
	// Every feature file is parsed before any scenario runs.
	features := make([][]language.Feature, len(units))
	for i, unit := range units {
		for _, src := range unit.Sources {
			feature, err := language.Parse(ctx, o.tp, o.fs, src)
			if err != nil {
				return nil, fmt.Errorf("orchestrator: %w", err)
			}
			features[i] = append(features[i], feature)
		}
	}
	var logs executor.Logs
	if plan.LogDir != "" {
		logs = newDirectoryLogs(o.fs, plan.LogDir)
	}
	result := &Result{Units: make([]UnitResult, 0, len(units))}
	for i, unit := range units {
		report, err := o.executor.Execute(ctx, executor.Execution{
			Logs:        logs,
			Features:    features[i],
			Concurrency: o.cfg.Execution.Concurrency,
			Timeout:     o.cfg.Execution.ScenarioTimeout,
		})
		if err != nil {
			return nil, fmt.Errorf("orchestrator: %s: %w", unit.Path, err)
		}
		result.Units = append(result.Units, UnitResult{Unit: unit, Scenarios: report.Scenarios})
	}
	return result, nil
}
