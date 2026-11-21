package ecosystem

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSplice(t *testing.T) {
	tests := []struct {
		name       string
		start, end int64
		with       string
		want       string
	}{
		{name: "a shorter value", start: 4, end: 9, with: "2", want: "v = 2;"},
		{name: "a longer value", start: 4, end: 9, with: "1.2.3.4", want: "v = 1.2.3.4;"},
		{name: "an insertion", start: 4, end: 4, with: "x", want: "v = x1.0.0;"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			content := []byte("v = 1.0.0;")

			// Act
			got := Splice(content, tt.start, tt.end, []byte(tt.with))

			// Assert
			assert.Equal(t, tt.want, string(got))
			assert.Equal(t, "v = 1.0.0;", string(content), "content is left as it was")
		})
	}
}
