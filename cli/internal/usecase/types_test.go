package usecase

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateResultValid(t *testing.T) {
	valid := ValidateFeatureReport{Scenarios: 1}
	invalid := ValidateFeatureReport{Err: errors.New("parser errors")}
	tests := []struct {
		name   string
		result *ValidateResult
		want   bool
	}{
		{name: "no feature file", result: &ValidateResult{}, want: true},
		{name: "every feature file valid", result: &ValidateResult{Features: []ValidateFeatureReport{valid, valid}}, want: true},
		{name: "one invalid feature file makes the result invalid", result: &ValidateResult{Features: []ValidateFeatureReport{valid, invalid}}, want: false},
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
