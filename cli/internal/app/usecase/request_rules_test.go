package usecase

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormaliseTags(t *testing.T) {
	// Act
	got := NormaliseTags([]string{" Smoke ", "API"})

	// Assert
	assert.Equal(t, []string{"smoke", "api"}, got)
}

func TestTagProblems(t *testing.T) {
	tests := []struct {
		name  string
		given []string
		want  []FieldError
	}{
		{name: "none", given: nil},
		{name: "valid", given: []string{"smoke", "api-v2"}},
		{name: "six", given: []string{"a", "b", "c", "d", "e", "f"}, want: []FieldError{InvalidField("tags", "more than 5 tags")}},
		{name: "a pattern miss", given: []string{"a", "Not_A_Tag"}, want: []FieldError{InvalidField("tags.1", "1 to 32 lowercase letters, digits and dashes")}},
		{name: "too long", given: []string{strings.Repeat("a", 33)}, want: []FieldError{InvalidField("tags.0", "1 to 32 lowercase letters, digits and dashes")}},
		{name: "a duplicate", given: []string{"a", "a"}, want: []FieldError{InvalidField("tags.1", "appears more than once")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := TagProblems(tt.given)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDescriptionProblems(t *testing.T) {
	tests := []struct {
		name  string
		given string
		want  []FieldError
	}{
		{name: "empty", given: ""},
		{name: "280 characters", given: strings.Repeat("é", 280)},
		{name: "281 characters", given: strings.Repeat("a", 281), want: []FieldError{InvalidField("description", "more than 280 characters")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := DescriptionProblems(tt.given)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
