package usecase

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

func BenchmarkReadScenarioLog(b *testing.B) {
	const line = `{"@timestamp":"2026-11-29T10:00:00.000000Z","level":"info","message":"checking the pipeline","logger":"engine","trace.id":"0af7651916cd43dd8448eb211c80319c"}` + "\n"
	for _, page := range []struct{ limit, items int }{{100, 100}, {0, 1000}} {
		for _, n := range []int{1000, 100000, 1000000} {
			b.Run(fmt.Sprintf("limit=%d/lines=%d", page.limit, n), func(b *testing.B) {
				planned := newTestScenario(testScenarioA, 3)
				started := model.RunStartedEvent{
					RunID: testExecutionID,
					Name:  "Release check",
					Path:  "/home/dev/features",
					At:    testNow,
					Features: []model.Feature{{
						ID: testFeatureID, Name: "Merge request pipelines", Source: planned.Pickle.Source,
					}},
					Scenarios: []model.Scenario{planned},
				}
				dir := b.TempDir()
				writeScenarioFile(b, dir, started.Scenarios[0].Directory, "logs.jsonl", new(strings.Repeat(line, n)))
				executions := &servicemock.MockBasedExecutionService{}
				expectView(executions, testExecutionID, viewedSnapshot(dir), started)
				u := newReadScenarioLogUseCase(executions)
				req := ReadScenarioLogRequest{ExecutionID: testExecutionID, ScenarioID: testScenarioA, Offset: 0, Limit: page.limit}
				got, err := u.Execute(b.Context(), req)
				require.NoError(b, err)
				require.Equal(b, n, got.Total)
				require.Len(b, got.Items, page.items)
				for b.Loop() {
					_, _ = u.Execute(b.Context(), req)
				}
			})
		}
	}
}
