package orchestrator

import (
	"context"
	"fmt"

	"github.com/spf13/afero"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/engine/executor"
	"github.com/delfimarime/sauron/cli/internal/engine/language"
)

type orchestrator struct {
	fs        afero.Fs
	parser    *language.Parser
	discovery Discovery
	executor  executor.Executor
	cfg       config.Configuration
}

// New returns the Orchestrator that finds units with discovery, parses their feature
// files with parser and runs them on the executor, as the configuration's execution
// settings say. fs holds the directory logs.
func New(fs afero.Fs, parser *language.Parser, discovery Discovery, exec executor.Executor, cfg config.Configuration) Orchestrator {
	return &orchestrator{fs: fs, parser: parser, discovery: discovery, executor: exec, cfg: cfg}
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
			feature, err := o.parser.Parse(ctx, src)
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
