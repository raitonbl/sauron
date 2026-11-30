package scheduler

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

func BenchmarkExecutionApplyRunStarted(b *testing.B) {
	encode := func(c service.ExecutionChange) service.APIEvent {
		return service.APIEvent{ExecutionID: c.Execution.ID}
	}
	for _, n := range []int{100, 500, 1000} {
		b.Run(fmt.Sprintf("scenarios=%d/encoder=stub", n), func(b *testing.B) {
			run := runStartedOf(n)
			var s *scheduler
			for b.Loop() {
				b.StopTimer()
				e, _ := newTestExecution(b)
				s = &scheduler{encode: encode, level2: event.New[service.APIEvent](event.WithReplay(replaySize))}
				e.publish = s.publish
				b.StartTimer()
				e.apply(run)
			}
			require.NotEmpty(b, s.level2.LastID())
		})
	}
}

// runStartedOf is the start of a run of scenarios scenarios in one feature.
func runStartedOf(scenarios int) service.RunStartedEvent {
	planned := make([]service.Scenario, scenarios)
	for i := range planned {
		planned[i] = newTestScenario(fmt.Sprintf("S%05d", i), int64(i+1))
	}
	return service.RunStartedEvent{
		RunID:     testExecutionID,
		Name:      "Release check",
		Path:      "/home/dev/features",
		At:        testNow,
		Features:  []service.Feature{{ID: testFeatureID, Name: "Merge request pipelines", Source: planned[0].Pickle.Source}},
		Scenarios: planned,
	}
}
