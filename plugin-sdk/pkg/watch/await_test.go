package watch

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
		name    string
		polls   []error
		wantErr error
		wantMsg string
	}{
		{name: "done once found", polls: []error{NotYet("no workflow found yet"), nil}},
		{name: "never found", polls: []error{NotYet("no workflow found yet")}, wantErr: ErrExpired, wantMsg: "watch: expired: context deadline exceeded: no workflow found yet"},
		{name: "the last pending text", polls: []error{NotYet("no workflow found yet"), NotYet("no job yet")}, wantErr: ErrExpired, wantMsg: "watch: expired: context deadline exceeded: no job yet"},
		{name: "a probe error fails at once", polls: []error{errDown}, wantErr: errDown, wantMsg: "connection refused"},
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
				err := Await(ctx, probe, func(int) error { return nil })

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.EqualError(t, err, tt.wantMsg)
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

func TestAwaitBacksOffWithTheInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		start := time.Now()
		var calls []time.Duration
		probe := func(context.Context) (int, error) {
			calls = append(calls, time.Since(start))
			return len(calls), nil
		}
		check := func(n int) error {
			if n < 4 {
				return NotYet("fewer than 4 probes")
			}
			return nil
		}

		// Act
		err := Await(ctx, probe, check, WithInterval(time.Second, 5*time.Second))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []time.Duration{0, time.Second, 3 * time.Second, 7 * time.Second}, calls)
	})
}
