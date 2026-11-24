package execution

import (
	"cmp"
	"slices"
	"strings"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/service"
)

type monitorDecoratorFunc func(next service.Monitor) service.Monitor

// decorateMonitor applies decorators, the first outermost.
func decorateMonitor(monitor service.Monitor, decorators ...monitorDecoratorFunc) service.Monitor {
	for _, decorator := range slices.Backward(decorators) {
		monitor = decorator(monitor)
	}
	return monitor
}

// broadcastMonitor notifies each of monitors in turn, skipping the nil ones.
func broadcastMonitor(monitors ...service.Monitor) service.Monitor {
	monitors = slices.DeleteFunc(slices.Clone(monitors), func(m service.Monitor) bool { return m == nil })
	return service.MonitorFunc(func(e service.Event) {
		for _, m := range monitors {
			m.Notify(e)
		}
	})
}

// withSerializedDeliveryDecorator lets one event at a time reach next, from whichever
// scenario's goroutine, so the events have one global order and next needs no lock. The
// lock is a channel, not a sync.Mutex, so that a sender waiting for it in a synctest bubble
// is durably blocked and the bubble's clock still advances.
func withSerializedDeliveryDecorator(next service.Monitor) service.Monitor {
	turn := make(chan struct{}, 1)
	return service.MonitorFunc(func(e service.Event) {
		turn <- struct{}{}
		defer func() { <-turn }()
		next.Notify(e)
	})
}

// withSecretMaskingDecorator masks the known secrets in the events' errors; the masked
// error still wraps the original, so errors.Is and errors.As hold.
func withSecretMaskingDecorator(mask config.SecretMask) monitorDecoratorFunc {
	return func(next service.Monitor) service.Monitor {
		return service.MonitorFunc(func(e service.Event) { next.Notify(maskEvent(mask, e)) })
	}
}

func maskEvent(mask config.SecretMask, e service.Event) service.Event {
	switch e := e.(type) {
	case service.StepFinished:
		e.Err = maskError(mask, e.Err)
		return e
	case service.ScenarioFinished:
		e.Result.Err = maskError(mask, e.Result.Err)
		return e
	case service.RunFinished:
		e.Err = maskError(mask, e.Err)
		return e
	default:
		return e
	}
}

func maskError(mask config.SecretMask, err error) error {
	if err == nil {
		return nil
	}
	text := mask.Mask(err.Error())
	if text == err.Error() {
		return err
	}
	return &maskedError{text: text, err: err}
}

type maskedError struct {
	text string
	err  error
}

func (e *maskedError) Error() string { return e.text }

func (e *maskedError) Unwrap() error { return e.err }

// scenarioResultCollector keeps the results of the ScenarioFinished events, for the run's
// ExecutionResult.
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

func (c *scenarioResultCollector) Notify(e service.Event) {
	if finished, ok := e.(service.ScenarioFinished); ok {
		c.results = append(c.results, finished.Result)
	}
}

// result is the run's planned scenarios and the finished ones' results, in the plan's order.
func (c *scenarioResultCollector) result() *service.ExecutionResult {
	results := slices.SortedStableFunc(slices.Values(c.results), func(a, b service.ScenarioResult) int {
		return cmp.Or(cmp.Compare(c.order[a.Scenario.Location()], c.order[b.Scenario.Location()]), writtenOrder(a, b))
	})
	return &service.ExecutionResult{Planned: c.planned, Results: results}
}

// writtenOrder sorts results by feature file, then in the order written: by line, then
// by AST ids.
func writtenOrder(a, b service.ScenarioResult) int {
	return cmp.Or(
		strings.Compare(a.Scenario.Source.Path, b.Scenario.Source.Path),
		cmp.Compare(a.Scenario.Line(), b.Scenario.Line()),
		strings.Compare(strings.Join(a.Scenario.AstNodeIds, ","), strings.Join(b.Scenario.AstNodeIds, ",")),
	)
}
