package runner

import (
	"cmp"
	"slices"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// scenarioResultCollector is the subscriber that keeps the results of the ScenarioFinishedEvent
// events, for the run's ExecutionResult, each with the planned scenario found by its Location:
// godog parses the files again, so the scenario a result carries has other ids than the plan's.
type scenarioResultCollector struct {
	planned []service.PlannedScenario
	// order is each planned scenario's place in the plan, by its Location.
	order   map[string]int
	results []service.ScenarioResult
}

func newScenarioResultCollector(planned []service.PlannedScenario) *scenarioResultCollector {
	order := make(map[string]int, len(planned))
	for i, p := range planned {
		order[p.Scenario.Location()] = i
	}
	return &scenarioResultCollector{planned: planned, order: order}
}

// consume keeps the results until events closes. It takes no lock: result is read once the
// bus has been waited for.
func (c *scenarioResultCollector) consume(events <-chan event.Envelope[service.Event]) {
	for env := range events {
		finished, ok := env.Event.(service.ScenarioFinishedEvent)
		if !ok {
			continue
		}
		result := finished.Result
		if i, planned := c.order[result.Scenario.Location()]; planned {
			result.Scenario = c.planned[i].Scenario
		}
		c.results = append(c.results, result)
	}
}

// result is the run's planned scenarios and the finished ones' results, in the plan's order.
func (c *scenarioResultCollector) result() *service.ExecutionResult {
	results := slices.SortedStableFunc(slices.Values(c.results), func(a, b service.ScenarioResult) int {
		return cmp.Or(cmp.Compare(c.order[a.Scenario.Location()], c.order[b.Scenario.Location()]), c.writtenOrder(a, b))
	})
	return &service.ExecutionResult{Planned: c.planned, Results: results}
}

// writtenOrder sorts results by feature file, then in the order written: by line, then
// by AST ids.
func (c *scenarioResultCollector) writtenOrder(a, b service.ScenarioResult) int {
	return cmp.Or(
		strings.Compare(a.Scenario.Source.Path, b.Scenario.Source.Path),
		cmp.Compare(a.Scenario.Line(), b.Scenario.Line()),
		strings.Compare(strings.Join(a.Scenario.AstNodeIds, ","), strings.Join(b.Scenario.AstNodeIds, ",")),
	)
}
