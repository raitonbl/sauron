package service

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/alitto/pond/v2"
	"github.com/spf13/afero"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

type executionService struct {
	parser    *Parser
	executor  executor
	fs        afero.Fs
	pool      pond.Pool
	discovery DiscoveryService
	cfg       config.Configuration
}

func newExecutionService(
	fs afero.Fs, parser *Parser,
	discovery DiscoveryService, exec executor,
	pool pond.Pool, cfg config.Configuration,
) ExecutionService {
	return &executionService{fs: fs, parser: parser, discovery: discovery, executor: exec, pool: pool, cfg: cfg}
}

func (s *executionService) Run(ctx context.Context, plan ExecutionPlan) (_ *ExecutionResult, err error) {
	sources, err := s.discovery.Discover(ctx, plan.Path)
	if err != nil {
		return nil, fmt.Errorf("execution: %w", err)
	}

	// Every feature file is parsed before any scenario runs.
	features := make([]Feature, 0, len(sources))
	for _, src := range sources {
		feature, err := s.parser.Parse(ctx, src)
		if err != nil {
			return nil, fmt.Errorf("execution: %w", err)
		}
		features = append(features, feature)
	}

	// The run's folder holds a folder per feature file, which holds a folder per
	// scenario: the files the scenarios share with their plugins.
	root, err := os.MkdirTemp("", "sauron-*")
	if err != nil {
		return nil, fmt.Errorf("execution: run dir: %w", err)
	}
	defer func() {
		if rmErr := os.RemoveAll(root); rmErr != nil {
			err = errors.Join(err, fmt.Errorf("execution: remove run dir: %w", rmErr))
		}
	}()

	var logs scenarioLogs
	if plan.LogDir != "" {
		logs = newDirectoryLogs(s.fs, plan.LogDir)
	}

	// Each feature file is a batch of its own; the pool bounds how many run at once.
	// The group does not take ctx: a batch that has not started when ctx ends still
	// runs, and records its scenarios as skipped.
	results := make([]FeatureResult, len(features))

	wg := s.pool.NewGroup()
	for i, feature := range features {
		wg.SubmitErr(func() error {
			report, err := s.executor.Execute(ctx, batch{
				Logs:    logs,
				Feature: feature,
				Root:    root,
				Timeout: s.cfg.Execution.ScenarioTimeout,
			})
			if err != nil {
				return fmt.Errorf("%s: %w", feature.Source.Path, err)
			}
			results[i] = FeatureResult{Source: feature.Source, Scenarios: report.Scenarios}
			return nil
		})
	}

	if err := wg.Wait(); err != nil {
		return nil, fmt.Errorf("execution: %w", err)
	}

	return &ExecutionResult{Features: results}, nil
}
