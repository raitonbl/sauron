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

var (
	errFinal     = errors.New("job reached FAILED")
	errRateLimit = errors.New("429 too many requests")
)

// answer is what a scripted probe returns on one call.
type answer struct {
	v    string
	done bool
	err  error
}

// script is a probe that returns its answers in order, repeating the last one, and
// records when it was called, relative to its creation.
type script struct {
	answers []answer
	start   time.Time
	calls   []time.Duration
}

func newScript(answers ...answer) *script {
	return &script{answers: answers, start: time.Now()}
}

func (s *script) probe(context.Context) (string, bool, error) {
	a := s.answers[min(len(s.calls), len(s.answers)-1)]
	s.calls = append(s.calls, time.Since(s.start))
	return a.v, a.done, a.err
}

func isRateLimit(err error) bool { return errors.Is(err, errRateLimit) }

func TestUntilReturnsWhenProbeIsDone(t *testing.T) {
	tests := []struct {
		name      string
		answers   []answer
		opts      []Option
		wantValue string
		wantCalls []time.Duration
	}{
		{
			name:      "the first probe is done",
			answers:   []answer{{v: "SUCCEEDED", done: true}},
			wantValue: "SUCCEEDED",
			wantCalls: []time.Duration{0},
		},
		{
			name:      "the third probe is done",
			answers:   []answer{{v: "PENDING"}, {v: "RUNNING"}, {v: "SUCCEEDED", done: true}},
			opts:      []Option{WithInterval(time.Second)},
			wantValue: "SUCCEEDED",
			wantCalls: []time.Duration{0, time.Second, 2 * time.Second},
		},
		{
			name:      "a retried error is followed by a done probe",
			answers:   []answer{{err: errRateLimit}, {v: "SUCCEEDED", done: true}},
			opts:      []Option{WithInterval(time.Second), WithRetryOn(isRateLimit)},
			wantValue: "SUCCEEDED",
			wantCalls: []time.Duration{0, time.Second},
		},
		{
			name:      "the default interval applies",
			answers:   []answer{{v: "RUNNING"}, {v: "SUCCEEDED", done: true}},
			wantValue: "SUCCEEDED",
			wantCalls: []time.Duration{0, DefaultInterval},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				s := newScript(tt.answers...)

				// Act
				got, err := Until(ctx, s.probe, tt.opts...)

				// Assert
				require.NoError(t, err)
				assert.Equal(t, tt.wantValue, got)
				assert.Equal(t, tt.wantCalls, s.calls)
			})
		})
	}
}

func TestUntilStopsOnAnError(t *testing.T) {
	tests := []struct {
		name      string
		opts      []Option
		answers   []answer
		wantValue string
		wantErr   error
	}{
		{
			name:      "an error with no retry",
			answers:   []answer{{v: "FAILED", err: errFinal}},
			wantValue: "FAILED",
			wantErr:   errFinal,
		},
		{
			name:      "an error the retry does not accept",
			opts:      []Option{WithRetryOn(isRateLimit)},
			answers:   []answer{{v: "FAILED", err: errFinal}},
			wantValue: "FAILED",
			wantErr:   errFinal,
		},
		{
			name:    "a retryable error with no retry",
			answers: []answer{{err: errRateLimit}},
			wantErr: errRateLimit,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				s := newScript(tt.answers...)

				// Act
				got, err := Until(ctx, s.probe, tt.opts...)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				assert.NotErrorIs(t, err, ErrExpired)
				assert.Equal(t, tt.wantValue, got)
				assert.Len(t, s.calls, 1)
			})
		})
	}
}

func TestUntilEndsWithTheCtx(t *testing.T) {
	tests := []struct {
		name      string
		answers   []answer
		opts      []Option
		cancelAt  time.Duration // 0 lets the deadline pass
		wantValue string
		wantErrs  []error
		notErrs   []error
	}{
		{
			name:      "the deadline passes and the last value comes back",
			answers:   []answer{{v: "PENDING"}, {v: "RUNNING"}},
			wantValue: "RUNNING",
			wantErrs:  []error{ErrExpired, context.DeadlineExceeded},
		},
		{
			name:      "the deadline passes after a retried error",
			answers:   []answer{{v: "RUNNING"}, {err: errRateLimit}},
			opts:      []Option{WithRetryOn(isRateLimit)},
			wantValue: "RUNNING",
			wantErrs:  []error{ErrExpired, context.DeadlineExceeded, errRateLimit},
		},
		{
			name:      "the ctx is canceled",
			answers:   []answer{{v: "RUNNING"}},
			cancelAt:  1500 * time.Millisecond,
			wantValue: "RUNNING",
			wantErrs:  []error{context.Canceled},
			notErrs:   []error{ErrExpired},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				ctx, cancel := context.WithTimeout(t.Context(), 3500*time.Millisecond)
				defer cancel()
				if tt.cancelAt > 0 {
					time.AfterFunc(tt.cancelAt, cancel)
				}
				s := newScript(tt.answers...)
				opts := append([]Option{WithInterval(time.Second)}, tt.opts...)

				// Act
				got, err := Until(ctx, s.probe, opts...)

				// Assert
				for _, want := range tt.wantErrs {
					assert.ErrorIs(t, err, want)
				}
				for _, not := range tt.notErrs {
					assert.NotErrorIs(t, err, not)
				}
				assert.Equal(t, tt.wantValue, got)
			})
		})
	}
}

func TestUntilBacksOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
		defer cancel()
		s := newScript(answer{v: "RUNNING"})

		// Act
		_, err := Until(ctx, s.probe, WithInterval(time.Second), WithBackoff(4*time.Second))

		// Assert
		require.ErrorIs(t, err, ErrExpired)
		assert.Equal(t, []time.Duration{0, time.Second, 3 * time.Second, 7 * time.Second, 11 * time.Second}, s.calls)
	})
}

func TestUntilRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name        string
		hasDeadline bool
		opts        []Option
		wantErr     error
	}{
		{name: "a ctx with no deadline", wantErr: ErrNoDeadline},
		{name: "a zero interval", hasDeadline: true, opts: []Option{WithInterval(0)}, wantErr: ErrInvalidOption},
		{name: "a negative interval", hasDeadline: true, opts: []Option{WithInterval(-time.Second)}, wantErr: ErrInvalidOption},
		{
			name:        "a backoff below the interval",
			hasDeadline: true,
			opts:        []Option{WithInterval(2 * time.Second), WithBackoff(time.Second)},
			wantErr:     ErrInvalidOption,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ctx := t.Context()
			if tt.hasDeadline {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, time.Minute)
				defer cancel()
			}
			s := newScript(answer{done: true})

			// Act
			_, err := Until(ctx, s.probe, tt.opts...)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Empty(t, s.calls, "the probe must not be called")
		})
	}
}
