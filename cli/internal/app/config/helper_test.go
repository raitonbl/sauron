package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNotOneOfError(t *testing.T) {
	tests := []struct {
		name    string
		allowed []string
		wantMsg string
	}{
		{name: "one", allowed: []string{"a"}, wantMsg: `kind "x" is not a`},
		{name: "two", allowed: []string{"a", "b"}, wantMsg: `kind "x" is not a or b`},
		{name: "three", allowed: []string{"a", "b", "c"}, wantMsg: `kind "x" is not a, b or c`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := notOneOfError("kind", "x", tt.allowed...)

			// Assert
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}
