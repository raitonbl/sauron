package expect

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/watch"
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

func TestAwait(t *testing.T) {
	errDown := errors.New("connection refused")
	tests := []struct {
		name        string
		polls       []error
		wantErr     error
		wantMessage string
	}{
		{name: "done once found", polls: []error{NotYet("no workflow found yet"), nil}},
		{name: "never found", polls: []error{NotYet("no workflow found yet")}, wantErr: watch.ErrExpired, wantMessage: "no workflow found yet"},
		{name: "a probe error fails at once", polls: []error{errDown}, wantErr: errDown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				n := 0
				probe := func(context.Context) (int, error) {
					err := tt.polls[min(n, len(tt.polls)-1)]
					n++
					return n, err
				}

				// Act
				err := Await(ctx, probe, func(int) (string, bool, error) { return "", true, nil })

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantMessage != "" {
					assert.ErrorContains(t, err, tt.wantMessage)
				}
			})
		})
	}
}

func TestNotYet(t *testing.T) {
	// Arrange
	what := "no job yet"

	// Act
	err := NotYet(what)

	// Assert
	require.ErrorIs(t, err, ErrNotYet)
	assert.EqualError(t, err, what)
}

func TestBoundCheck(t *testing.T) {
	tests := []struct {
		name    string
		bound   Bound
		took    time.Duration
		wantErr error
	}{
		{"at most, under", AtMost, 4 * time.Minute, nil},
		{"at most, equal", AtMost, 5 * time.Minute, nil},
		{"at most, over", AtMost, 6 * time.Minute, ErrNotMet},
		{"at least, over", AtLeast, 6 * time.Minute, nil},
		{"at least, equal", AtLeast, 5 * time.Minute, nil},
		{"at least, under", AtLeast, 4 * time.Minute, ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			b := tt.bound

			// Act
			err := b.Check("job build", tt.took, 5*time.Minute)

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}
