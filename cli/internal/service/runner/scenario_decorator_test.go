package runner

import (
	"sync"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// TestDecorateInitializerOrder checks that the first decorator is the outermost and that the initializer is
// called with the dir and the reporter the decorated initializer was.
func TestDecorateInitializerOrder(t *testing.T) {
	// Arrange
	var calls []string
	named := func(name string) scenarioDecorator {
		return scenarioDecoratorFunc(func(next scenarioHooks) scenarioHooks {
			return func(s *scenarioHookState, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
				calls = append(calls, name+" in")
				next(s, dir, report, sc)
				calls = append(calls, name+" out")
			}
		})
	}
	var gotDir string
	initializer := func(dir service.FeatureDir, report service.ActivityReporter, _ *godog.ScenarioContext) {
		calls = append(calls, "initializer")
		gotDir, _ = dir("")
		report(nil, service.EngineActivity{})
	}
	reported := 0
	dir := func(string) (string, error) { return "the dir", nil }
	report := func(*godog.Scenario, service.EngineActivity) { reported++ }

	// Act
	(&godogSuiteRunner{}).decorateInitializer(initializer, named("a"), named("b"), named("c"))(dir, report, nil)

	// Assert
	assert.Equal(t, []string{"a in", "b in", "c in", "initializer", "c out", "b out", "a out"}, calls)
	assert.Equal(t, "the dir", gotDir)
	assert.Equal(t, 1, reported)
}

// TestDecorateInitializerMakesOneHookStatePerScenario calls one decorated initializer from several goroutines,
// as a suite at a concurrency above 1 does: every decorator of a call is handed the same
// scenarioHookState, and no two calls share one.
func TestDecorateInitializerMakesOneHookStatePerScenario(t *testing.T) {
	// Arrange
	const scenarios = 3
	var (
		mu   sync.Mutex
		seen = map[*scenarioHookState]int{}
	)
	keeping := scenarioDecoratorFunc(func(next scenarioHooks) scenarioHooks {
		return func(s *scenarioHookState, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
			mu.Lock()
			seen[s]++
			mu.Unlock()
			next(s, dir, report, sc)
		}
	})
	initializer := (&godogSuiteRunner{}).decorateInitializer(func(service.FeatureDir, service.ActivityReporter, *godog.ScenarioContext) {}, keeping, keeping)

	// Act
	var wg sync.WaitGroup
	for range scenarios {
		wg.Go(func() { initializer(nil, nil, nil) })
	}
	wg.Wait()

	// Assert
	require.Len(t, seen, scenarios, "a scenarioHookState per call")
	for s, decorators := range seen {
		require.NotNil(t, s)
		assert.Equal(t, 2, decorators, "both decorators of a call got the same scenarioHookState")
	}
}
