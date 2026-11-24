package service

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/alitto/pond/v2"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

type executionService struct {
	parser    *Parser
	executor  executor
	pool      pond.Pool
	discovery DiscoveryService
	cfg       config.Configuration
}

func newExecutionService(
	parser *Parser,
	discovery DiscoveryService, exec executor,
	pool pond.Pool, cfg config.Configuration,
) ExecutionService {
	return &executionService{parser: parser, discovery: discovery, executor: exec, pool: pool, cfg: cfg}
}

func (s *executionService) Run(ctx context.Context, plan ExecutionPlan) (_ *ExecutionResult, err error) {
	features, parts, err := s.parse(ctx, plan.Path)
	if err != nil {
		return nil, err
	}

	// The run's folder holds a folder per batch, which holds a folder per scenario: the
	// files the scenarios share with their plugins.
	root, err := os.MkdirTemp("", "sauron-*")
	if err != nil {
		return nil, fmt.Errorf("execution: run dir: %w", err)
	}
	defer func() {
		if rmErr := os.RemoveAll(root); rmErr != nil {
			err = errors.Join(err, fmt.Errorf("execution: remove run dir: %w", rmErr))
		}
	}()

	logs := scenarioLogs(discardLogs{})
	if plan.LogDir != "" {
		logs = newDirectoryLogs(plan.LogDir, features)
	}

	reports, err := s.execute(ctx, parts, batch{Logs: logs, Root: root, Timeout: s.cfg.Execution.ScenarioTimeout})
	if err != nil {
		return nil, err
	}

	results := make([]FeatureResult, len(features))
	for i, feature := range features {
		results[i] = FeatureResult{Source: feature.Source}
		for _, r := range reports[i] {
			results[i].Scenarios = append(results[i].Scenarios, r.Scenarios...)
		}
	}
	return &ExecutionResult{Features: results}, nil
}

// parse reads every feature file, and splits each into its batches, before anything runs.
func (s *executionService) parse(ctx context.Context, path string) (features []Feature, parts [][]Feature, err error) {
	sources, err := s.discovery.Discover(ctx, path)
	if err != nil {
		return nil, nil, fmt.Errorf("execution: %w", err)
	}
	for _, src := range sources {
		feature, err := s.parser.Parse(ctx, src)
		if err != nil {
			return nil, nil, fmt.Errorf("execution: %w", err)
		}
		split, err := splitScenarios(feature)
		if err != nil {
			return nil, nil, err
		}
		features = append(features, feature)
		parts = append(parts, split)
	}
	return features, parts, nil
}

// execute runs each part of each feature file as a batch of its own; the pool bounds how
// many run at once. The group does not take ctx: a batch that has not started when ctx
// ends still runs, and records its scenarios as skipped. The reports keep the parts' order.
func (s *executionService) execute(ctx context.Context, parts [][]Feature, run batch) ([][]*report, error) {
	reports := make([][]*report, len(parts))
	wg := s.pool.NewGroup()
	for i, split := range parts {
		reports[i] = make([]*report, len(split))
		for j, part := range split {
			b := run
			b.Feature = part
			wg.SubmitErr(func() error {
				report, err := s.executor.Execute(ctx, b)
				if err != nil {
					return fmt.Errorf("%s: %w", part.Source.Path, err)
				}
				reports[i][j] = report
				return nil
			})
		}
	}
	if err := wg.Wait(); err != nil {
		return nil, fmt.Errorf("execution: %w", err)
	}
	return reports, nil
}
