package usecase

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

func BenchmarkEncodeExecutionChange(b *testing.B) {
	for _, n := range []int{100, 500, 1000} {
		b.Run(fmt.Sprintf("scenarios=%d", n), func(b *testing.B) {
			planned := make([]model.Scenario, n)
			for i := range planned {
				planned[i] = newTestScenario(fmt.Sprintf("S%05d", i), int64(i+1))
			}
			var state model.RunState
			change := state.Apply(model.RunStartedEvent{
				RunID:     testExecutionID,
				Name:      "Release check",
				Path:      "/home/dev/features",
				At:        testNow,
				Features:  []model.Feature{{ID: testFeatureID, Name: "Merge request pipelines", Source: planned[0].Pickle.Source}},
				Scenarios: planned,
			})
			require.Len(b, change.Scenarios, n)
			changes := make([]model.ExecutionChange, n)
			for i, sc := range change.Scenarios {
				changes[i] = model.ExecutionChange{
					Kind: model.ScenarioStateChanged, Execution: model.ExecutionSnapshot{ID: testExecutionID}, Run: &state, Scenario: sc,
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
