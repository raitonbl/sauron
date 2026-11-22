package expect

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

// inBubble runs f on a fake clock, with a ctx that ends after a minute, so watches
// finish at once.
func inBubble(t *testing.T, f func(t *testing.T, ctx context.Context)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		f(t, ctx)
	})
}

func TestBoundCheck(t *testing.T) {
	tests := []struct {
		name    string
		bound   bound
		took    time.Duration
		wantErr error
	}{
		{"at most, under", atMost, 4 * time.Minute, nil},
		{"at most, equal", atMost, 5 * time.Minute, nil},
		{"at most, over", atMost, 6 * time.Minute, ErrNotMet},
		{"at least, over", atLeast, 6 * time.Minute, nil},
		{"at least, equal", atLeast, 5 * time.Minute, nil},
		{"at least, under", atLeast, 4 * time.Minute, ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			b := tt.bound

			// Act
			err := b.check("job build", tt.took, 5*time.Minute)

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}
