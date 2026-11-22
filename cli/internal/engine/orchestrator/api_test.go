package orchestrator

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/delfimarime/sauron/cli/internal/engine/executor"
)

func TestResultPassed(t *testing.T) {
	ok := UnitResult{Scenarios: []executor.ScenarioResult{{Outcome: executor.OutcomePassed}}}
	failed := UnitResult{Scenarios: []executor.ScenarioResult{{Outcome: executor.OutcomePassed}, {Outcome: executor.OutcomeErrored}}}
	tests := []struct {
		name   string
		result *Result
		want   bool
	}{
		{name: "no unit", result: &Result{}, want: true},
		{name: "every unit passed", result: &Result{Units: []UnitResult{{}, ok}}, want: true},
		{name: "one failed scenario fails its unit and the result", result: &Result{Units: []UnitResult{ok, failed}}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.result.Passed()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
