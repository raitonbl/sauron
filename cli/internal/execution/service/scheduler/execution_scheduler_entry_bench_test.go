package scheduler

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

func BenchmarkExecutionApplyRunStarted(b *testing.B) {
	encode := func(c model.ExecutionChange) model.APIEvent {
		return model.APIEvent{ExecutionID: c.Execution.ID}
	}
	for _, n := range []int{100, 500, 1000} {
		b.Run(fmt.Sprintf("scenarios=%d/encoder=stub", n), func(b *testing.B) {
			run := runStartedOf(n)
			var s *scheduler
			for b.Loop() {
				b.StopTimer()
				e, _ := newTestExecution(b)
				s = &scheduler{encode: encode, apiEvents: event.New[model.APIEvent](event.WithReplay(replaySize))}
				e.publish = s.publish
				b.StartTimer()
				e.apply(run)
			}
			require.NotEmpty(b, s.apiEvents.LastID())
		})
	}
}

func runStartedOf(scenarios int) model.RunStartedEvent {
	planned := make([]model.Scenario, scenarios)
	for i := range planned {
		planned[i] = newTestScenario(fmt.Sprintf("S%05d", i), int64(i+1))
	}
	return model.RunStartedEvent{
		RunID:     testExecutionID,
		Name:      "Release check",
		Path:      "/home/dev/features",
		At:        testNow,
		Features:  []model.Feature{{ID: testFeatureID, Name: "Merge request pipelines", Source: planned[0].Pickle.Source}},
		Scenarios: planned,
	}
}
