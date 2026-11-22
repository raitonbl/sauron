package usecase

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateResultValid(t *testing.T) {
	valid := ValidateUnitReport{Features: []ValidateFeatureReport{{Scenarios: 1}}}
	invalid := ValidateUnitReport{Features: []ValidateFeatureReport{{Err: errors.New("parser errors")}}}
	tests := []struct {
		name   string
		result *ValidateResult
		want   bool
	}{
		{name: "no unit", result: &ValidateResult{}, want: true},
		{name: "every unit valid", result: &ValidateResult{Units: []ValidateUnitReport{valid, valid}}, want: true},
		{name: "one invalid feature makes its unit and the result invalid", result: &ValidateResult{Units: []ValidateUnitReport{valid, invalid}}, want: false},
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
