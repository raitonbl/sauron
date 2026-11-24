// Package execution runs a run's feature files on godog.
package execution

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/alitto/pond/v2"
	"github.com/failsafe-go/failsafe-go/bulkhead"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/service"
)

type executionService struct {
	parser    service.FeatureParser
	discovery service.DiscoveryService
	runner    suiteRunner
	cfg       config.Configuration
}

func newExecutionService(parser service.FeatureParser, discovery service.DiscoveryService, runner suiteRunner, cfg config.Configuration) service.ExecutionService {
	return &executionService{parser: parser, discovery: discovery, runner: runner, cfg: cfg}
}

func (s *executionService) Run(ctx context.Context, plan service.ExecutionPlan) (_ *service.ExecutionResult, err error) {
	parsed, err := s.parse(ctx, plan.Path)
	if err != nil {
		return nil, err
	}

	// The run's folder holds a folder per feature file of each suite, which holds a folder
	// per scenario: the files the scenarios share with their plugins.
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
		logs = newDirectoryLogs(plan.LogDir, parsed.Features)
	}

	reports, err := s.execute(ctx, parsed, suite{Logs: logs, Root: root, Timeout: s.cfg.Execution.ScenarioTimeout})
	if err != nil {
		return nil, err
	}
	return &service.ExecutionResult{Features: byFeature(parsed.Features, reports)}, nil
}

// parse reads every feature file, and plans the suites, before anything runs. A file that
// cannot be read fails the run before a group error does.
func (s *executionService) parse(ctx context.Context, path string) (suitePlan, error) {
	sources, err := s.discovery.Discover(ctx, path)
	if err != nil {
		return suitePlan{}, fmt.Errorf("execution: %w", err)
	}
	features := make([]service.Feature, 0, len(sources))
	var groupErr error
	for _, src := range sources {
		feature, err := s.parser.Parse(ctx, src)
		switch {
		case err == nil:
		case len(feature.Pickles) == 0:
			return suitePlan{}, fmt.Errorf("execution: %w", err)
		case groupErr == nil:
			groupErr = firstOf(err)
		}
		features = append(features, feature)
	}
	if groupErr != nil {
		return suitePlan{}, fmt.Errorf("execution: %w", groupErr)
	}
	return planSuites(features), nil
}

// firstOf gives the first error err joins: a run reports one group error, validate them all.
func firstOf(err error) error {
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		return joined.Unwrap()[0]
	}
	return err
}

// execute runs every suite at once, each a task of a pool of their number, so a suite
// waits only for the run's permits, never for a worker. The pool is not stopped: once the
// group is done its queue is empty, and its workers exit. The group does not take ctx: a
// suite that has not started when ctx ends still runs, and records its scenarios as skipped.
func (s *executionService) execute(ctx context.Context, plan suitePlan, base suite) ([]*report, error) {
	n := s.cfg.Concurrency()
	limit := bulkhead.New[any](uint(n))
	suites := make([]suite, 0, len(plan.Groups)+1)
	if plan.Ungrouped != nil {
		suites = append(suites, base.of(*plan.Ungrouped, n, newPermitPerScenario(limit)))
	}
	for _, group := range plan.Groups {
		suites = append(suites, base.of(group, 1, permitPerGroup{limit}))
	}

	reports := make([]*report, len(suites))
	wg := pond.NewPool(len(suites)).NewGroup()
	for i, b := range suites {
		wg.SubmitErr(func() error {
			report, err := s.runner.Run(ctx, b)
			reports[i] = report
			return err
		})
	}
	if err := wg.Wait(); err != nil {
		return nil, fmt.Errorf("execution: %w", err)
	}
	return reports, nil
}

// byFeature regroups the suites' results into one FeatureResult per feature file, in the
// features' order, each in the order written.
func byFeature(features []service.Feature, reports []*report) []service.FeatureResult {
	results := make([]service.FeatureResult, len(features))
	index := make(map[string]int, len(features))
	for i, f := range features {
		results[i] = service.FeatureResult{Source: f.Source}
		index[f.Source.Path] = i
	}
	for _, r := range reports {
		for _, scenario := range r.Scenarios {
			i := index[scenario.Scenario.Source.Path]
			results[i].Scenarios = append(results[i].Scenarios, scenario)
		}
	}
	for _, r := range results {
		slices.SortStableFunc(r.Scenarios, writtenOrder)
	}
	return results
}
