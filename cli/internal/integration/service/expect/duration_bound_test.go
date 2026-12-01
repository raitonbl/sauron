package expect

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

func TestDurationBoundCheck(t *testing.T) {
	tests := []struct {
		name    string
		bound   durationBound
		took    time.Duration
		wantErr error
		// Set for a mismatch: what was expected, then what was found.
		wantMismatch []string
	}{
		{"at most, under", atMost, 4 * time.Minute, nil, nil},
		{"at most, equal", atMost, 5 * time.Minute, nil, nil},
		{"at most, over", atMost, 6 * time.Minute, ErrNotMet, []string{"at most 5m0s", "6m0s"}},
		{"at least, over", atLeast, 6 * time.Minute, nil, nil},
		{"at least, equal", atLeast, 5 * time.Minute, nil, nil},
		{"at least, under", atLeast, 4 * time.Minute, ErrNotMet, []string{"at least 5m0s", "4m0s"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			b := tt.bound

			// Act
			err := b.check("job build", tt.took, 5*time.Minute)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantMismatch != nil {
				mismatch, ok := errors.AsType[*step.MismatchError](err)
				require.True(t, ok)
				assert.Equal(t, tt.wantMismatch, []string{mismatch.Expected, mismatch.Actual})
			}
		})
	}
}
