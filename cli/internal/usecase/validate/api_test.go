package validate

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResultValid(t *testing.T) {
	valid := UnitReport{Features: []FeatureReport{{Scenarios: 1}}}
	invalid := UnitReport{Features: []FeatureReport{{Err: errors.New("parser errors")}}}
	tests := []struct {
		name   string
		result *Result
		want   bool
	}{
		{name: "no unit", result: &Result{}, want: true},
		{name: "every unit valid", result: &Result{Units: []UnitReport{valid, valid}}, want: true},
		{name: "one invalid feature makes its unit and the result invalid", result: &Result{Units: []UnitReport{valid, invalid}}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.result.Valid()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
