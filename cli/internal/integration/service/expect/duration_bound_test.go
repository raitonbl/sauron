package expect

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDurationBoundCheck(t *testing.T) {
	tests := []struct {
		name    string
		bound   durationBound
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
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}
