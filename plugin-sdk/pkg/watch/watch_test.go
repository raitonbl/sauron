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

var errFinal = errors.New("job reached FAILED")

// answer is what a scripted probe returns on one call.
type answer struct {
	v   string
	err error
}

// pending is an answer that keeps the watch waiting, having seen v.
func pending(v string) answer {
	return answer{v: v, err: NotYet("the job is " + v)}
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

func (s *script) probe(context.Context) (string, error) {
	a := s.answers[min(len(s.calls), len(s.answers)-1)]
	s.calls = append(s.calls, time.Since(s.start))
	return a.v, a.err
}

func TestUntilReturnsWhenProbeIsDone(t *testing.T) {
	tests := []struct {
		name      string
		answers   []answer
		wantValue string
		wantCalls []time.Duration
	}{
		{
			name:      "the first probe is done",
			answers:   []answer{{v: "SUCCEEDED"}},
			wantValue: "SUCCEEDED",
			wantCalls: []time.Duration{0},
		},
		{
			name:      "the third probe is done",
			answers:   []answer{pending("PENDING"), pending("RUNNING"), {v: "SUCCEEDED"}},
			wantValue: "SUCCEEDED",
			wantCalls: []time.Duration{0, interval, 2 * interval},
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
				got, err := Until(ctx, s.probe)

				// Assert
				require.NoError(t, err)
				assert.Equal(t, tt.wantValue, got)
				assert.Equal(t, tt.wantCalls, s.calls)
			})
		})
	}
}

func TestUntilStopsOnAnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		s := newScript(answer{v: "FAILED", err: errFinal})

		// Act
		got, err := Until(ctx, s.probe)

		// Assert
		require.ErrorIs(t, err, errFinal)
		assert.NotErrorIs(t, err, ErrExpired)
		assert.Equal(t, "FAILED", got)
		assert.Len(t, s.calls, 1)
	})
}

func TestUntilEndsWithTheCtx(t *testing.T) {
	tests := []struct {
		name      string
		answers   []answer
		cancelAt  time.Duration // 0 lets the deadline pass
		wantValue string
		wantErrs  []error
		notErrs   []error
		wantMsg   string
	}{
		{
			name:      "the deadline passes and the last value comes back",
			answers:   []answer{pending("PENDING"), pending("RUNNING")},
			wantValue: "RUNNING",
			wantErrs:  []error{ErrExpired, context.DeadlineExceeded},
			wantMsg:   "watch: expired: context deadline exceeded",
		},
		{
			name:      "the ctx is canceled",
			answers:   []answer{pending("RUNNING")},
			cancelAt:  interval + interval/2,
			wantValue: "RUNNING",
			wantErrs:  []error{context.Canceled},
			notErrs:   []error{ErrExpired},
			wantMsg:   "watch: context canceled",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				ctx, cancel := context.WithTimeout(t.Context(), 3*interval+interval/2)
				defer cancel()
				if tt.cancelAt > 0 {
					time.AfterFunc(tt.cancelAt, cancel)
				}
				s := newScript(tt.answers...)

				// Act
				got, err := Until(ctx, s.probe)

				// Assert
				for _, want := range tt.wantErrs {
					assert.ErrorIs(t, err, want)
				}
				for _, not := range tt.notErrs {
					assert.NotErrorIs(t, err, not)
				}
				assert.EqualError(t, err, tt.wantMsg)
				assert.Equal(t, tt.wantValue, got)
			})
		})
	}
}

func TestUntilRejectsACtxWithNoDeadline(t *testing.T) {
	// Arrange
	s := newScript(answer{})

	// Act
	_, err := Until(t.Context(), s.probe)

	// Assert
	require.ErrorIs(t, err, errNoDeadline)
	assert.Empty(t, s.calls, "the probe must not be called")
}

func TestUntilBacksOffWithTheInterval(t *testing.T) {
	tests := []struct {
		name      string
		opts      []Option
		probes    int
		wantCalls []time.Duration
	}{
		{
			name:      "the interval doubles up to the max",
			opts:      []Option{WithInterval(time.Second, 5*time.Second)},
			probes:    6,
			wantCalls: []time.Duration{0, 1 * time.Second, 3 * time.Second, 7 * time.Second, 12 * time.Second, 17 * time.Second},
		},
		{
			name:      "initial equal to max is a fixed interval",
			opts:      []Option{WithInterval(2*time.Second, 2*time.Second)},
			probes:    4,
			wantCalls: []time.Duration{0, 2 * time.Second, 4 * time.Second, 6 * time.Second},
		},
		{
			name:      "no option keeps the fixed default",
			probes:    3,
			wantCalls: []time.Duration{0, interval, 2 * interval},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				answers := make([]answer, tt.probes)
				for i := range tt.probes - 1 {
					answers[i] = pending("RUNNING")
				}
				s := newScript(answers...)

				// Act
				_, err := Until(ctx, s.probe, tt.opts...)

				// Assert
				require.NoError(t, err)
				assert.Equal(t, tt.wantCalls, s.calls)
			})
		})
	}
}

func TestUntilWithAnIntervalEndsWithTheCtxBetweenProbes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		s := newScript(pending("RUNNING"))

		// Act
		got, err := Until(ctx, s.probe, WithInterval(time.Second, 5*time.Second))

		// Assert
		require.ErrorIs(t, err, ErrExpired)
		assert.Equal(t, "RUNNING", got)
		assert.Equal(t, []time.Duration{0, time.Second}, s.calls)
	})
}

func TestUntilReportsEachProbeThatKeepsWaiting(t *testing.T) {
	type report struct {
		attempt int
		pending string
	}
	tests := []struct {
		name    string
		answers []answer
		want    []report
	}{
		{name: "done at once", answers: []answer{{v: "SUCCEEDED"}}},
		{
			name:    "two probes wait",
			answers: []answer{pending("PENDING"), pending("RUNNING"), {v: "SUCCEEDED"}},
			want:    []report{{1, "the job is PENDING"}, {2, "the job is RUNNING"}},
		},
		{name: "a failure is no progress", answers: []answer{{err: errFinal}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				s := newScript(tt.answers...)
				var got []report
				progress := WithProgress(func(_ context.Context, attempt int, pending string) {
					got = append(got, report{attempt, pending})
				})

				// Act
				_, _ = Until(ctx, s.probe, progress)

				// Assert
				assert.Equal(t, tt.want, got)
			})
		})
	}
}
