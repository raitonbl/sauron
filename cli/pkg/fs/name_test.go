package fs

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsName(t *testing.T) {
	tests := []struct {
		name  string
		given string
		want  bool
	}{
		{name: "a name", given: "alpha", want: true},
		{name: "a name with a dot", given: "a.feature", want: true},
		{name: "hidden", given: ".git", want: true},
		{name: "empty", given: ""},
		{name: "dot", given: "."},
		{name: "dot dot", given: ".."},
		{name: "a slash", given: "a/b"},
		{name: "a backslash", given: `a\b`},
		{name: "a parent", given: "../a"},
		{name: "absolute", given: "/etc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := IsName(tt.given)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
