package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/alitto/pond/v2"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/failsafe-go/failsafe-go/bulkhead"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

type executionService struct {
	parser    *Parser
	executor  executor
	discovery DiscoveryService
	cfg       config.Configuration
}

func newExecutionService(parser *Parser, discovery DiscoveryService, exec executor, cfg config.Configuration) ExecutionService {
	return &executionService{parser: parser, discovery: discovery, executor: exec, cfg: cfg}
}

func (s *executionService) Run(ctx context.Context, plan ExecutionPlan) (_ *ExecutionResult, err error) {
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
	return &ExecutionResult{Features: byFeature(parsed.Features, reports)}, nil
}

// parse reads every feature file, and plans the suites, before anything runs.
func (s *executionService) parse(ctx context.Context, path string) (suitePlan, error) {
	sources, err := s.discovery.Discover(ctx, path)
	if err != nil {
		return suitePlan{}, fmt.Errorf("execution: %w", err)
	}
	features := make([]Feature, 0, len(sources))
	for _, src := range sources {
		feature, err := s.parser.Parse(ctx, src)
		if err != nil {
			return suitePlan{}, fmt.Errorf("execution: %w", err)
		}
		features = append(features, feature)
	}
	plan, err := planSuites(features)
	if err != nil {
		return suitePlan{}, fmt.Errorf("execution: %w", err)
	}
	plan.Features = features
	return plan, nil
}

// execute runs every suite at once, each a task of a pool of their number, so a suite
// waits only for the run's slots, never for a worker. The pool is not stopped: once the
// group is done its queue is empty, and its workers exit. The group does not take ctx: a
// suite that has not started when ctx ends still runs, and records its scenarios as skipped.
func (s *executionService) execute(ctx context.Context, plan suitePlan, base suite) ([]*report, error) {
	n := s.cfg.Concurrency()
	slots := bulkhead.New[any](uint(n))
	suites := make([]suite, 0, len(plan.Groups)+1)
	if plan.Ungrouped != nil {
		suites = append(suites, base.of(*plan.Ungrouped, n, newScenarioSlot(slots)))
	}
	for _, group := range plan.Groups {
		suites = append(suites, base.of(group, 1, groupSlot{slots}))
	}

	reports := make([]*report, len(suites))
	wg := pond.NewPool(len(suites)).NewGroup()
	for i, b := range suites {
		wg.SubmitErr(func() error {
			report, err := s.executor.Execute(ctx, b)
			reports[i] = report
			return err
		})
	}
	if err := wg.Wait(); err != nil {
		return nil, fmt.Errorf("execution: %w", err)
	}
	return reports, nil
}

// of is s running spec's scenarios.
func (s suite) of(spec suiteSpec, concurrency int, slot slotRule) suite {
	s.Features = make([]Feature, len(spec.Features))
	for i, f := range spec.Features {
		f.Pickles = slices.DeleteFunc(slices.Clone(f.Pickles), func(p *messages.Pickle) bool {
			group, _ := groupOf(p) // planSuites has refused every conflict
			return group != spec.Group
		})
		s.Features[i] = f
	}
	s.Tags, s.Concurrency, s.Slot = spec.Tags, concurrency, slot
	return s
}

// byFeature regroups the suites' results into one FeatureResult per feature file, in the
// features' order, each in the order written.
func byFeature(features []Feature, reports []*report) []FeatureResult {
	results := make([]FeatureResult, len(features))
	index := make(map[string]int, len(features))
	for i, f := range features {
		results[i] = FeatureResult{Source: f.Source}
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
