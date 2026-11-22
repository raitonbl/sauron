package executor

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOutcomeString(t *testing.T) {
	tests := []struct {
		outcome Outcome
		want    string
	}{
		{outcome: OutcomePassed, want: "passed"},
		{outcome: OutcomeFailed, want: "failed"},
		{outcome: OutcomeErrored, want: "errored"},
		{outcome: OutcomeSkipped, want: "skipped"},
		{outcome: Outcome(0), want: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			// Act
			got := tt.outcome.String()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
