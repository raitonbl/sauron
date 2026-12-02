package runner

import (
	"sync"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecorateInitializerOrder(t *testing.T) {
	// Arrange
	var calls []string
	named := func(name string) scenarioDecorator {
		return func(next scenarioHookRegistrar) scenarioHookRegistrar {
			return func(s *scenarioHookState, sc *godog.ScenarioContext) {
				calls = append(calls, name+" in")
				next(s, sc)
				calls = append(calls, name+" out")
			}
		}
	}
	initializer := func(*godog.ScenarioContext) { calls = append(calls, "initializer") }

	// Act
	(&godogSuiteRunner{}).decorateInitializer(initializer, named("a"), named("b"), named("c"))(nil)

	// Assert
	assert.Equal(t, []string{"a in", "b in", "c in", "initializer", "c out", "b out", "a out"}, calls)
}

// A suite at a concurrency above 1 calls one decorated initializer from several goroutines.
func TestDecorateInitializerMakesOneHookStatePerScenario(t *testing.T) {
	// Arrange
	const scenarios = 3
	var (
		mu   sync.Mutex
		seen = map[*scenarioHookState]int{}
	)
	keeping := func(next scenarioHookRegistrar) scenarioHookRegistrar {
		return func(s *scenarioHookState, sc *godog.ScenarioContext) {
			mu.Lock()
			seen[s]++
			mu.Unlock()
			next(s, sc)
		}
	}
	initializer := (&godogSuiteRunner{}).decorateInitializer(func(*godog.ScenarioContext) {}, keeping, keeping)

	// Act
	var wg sync.WaitGroup
	for range scenarios {
		wg.Go(func() { initializer(nil) })
	}
	wg.Wait()

	// Assert
	require.Len(t, seen, scenarios, "a scenarioHookState per call")
	for s, decorators := range seen {
		require.NotNil(t, s)
		assert.Equal(t, 2, decorators, "both decorators of a call got the same scenarioHookState")
	}
}
