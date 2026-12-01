package usecase

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
)

func BenchmarkEncodeExecutionChange(b *testing.B) {
	for _, n := range []int{100, 500, 1000} {
		b.Run(fmt.Sprintf("scenarios=%d", n), func(b *testing.B) {
			planned := make([]service.Scenario, n)
			for i := range planned {
				planned[i] = newTestScenario(fmt.Sprintf("S%05d", i), int64(i+1))
			}
			var state service.RunState
			change := state.Apply(service.RunStartedEvent{
				RunID:     testExecutionID,
				Name:      "Release check",
				Path:      "/home/dev/features",
				At:        testNow,
				Features:  []service.Feature{{ID: testFeatureID, Name: "Merge request pipelines", Source: planned[0].Pickle.Source}},
				Scenarios: planned,
			})
			require.Len(b, change.Scenarios, n)
			changes := make([]service.ExecutionChange, n)
			for i, sc := range change.Scenarios {
				changes[i] = service.ExecutionChange{
					Kind: service.ScenarioStateChanged, Execution: service.ExecutionSnapshot{ID: testExecutionID}, Run: &state, Scenario: sc,
				}
			}
			for b.Loop() {
				for _, c := range changes {
					encodeExecutionChange(c)
				}
			}
		})
	}
}
