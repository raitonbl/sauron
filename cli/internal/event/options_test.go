package event

import (
	"testing"

	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithClock(t *testing.T) {
	// Arrange
	b := New[int](WithClock(testClock(t0)))

	// Act
	id := b.Publish(1)

	// Assert
	parsed, err := ulid.ParseStrict(id)
	require.NoError(t, err)
	assert.Equal(t, ulid.Timestamp(t0), parsed.Time())
}

func TestWithBuffer(t *testing.T) {
	// Arrange
	b := New[int]()
	sub := b.Subscribe("", WithBuffer[int](2))

	// Act
	ids := publishN(b, 3)

	// Assert
	got, open := queued(sub.C())
	assert.Equal(t, ids[:2], idsOf(got))
	assert.False(t, open)
}

func TestWithReplay(t *testing.T) {
	tests := []struct {
		name      string
		opts      []Option
		from      func(ids []string) string
		wantIDs   func(ids []string) []string
		wantReset bool
	}{
		{
			name:      "evicted id",
			opts:      []Option{WithReplay(3)},
			from:      func(ids []string) string { return ids[0] },
			wantIDs:   func(ids []string) []string { return ids[3:] },
			wantReset: true,
		},
		{
			name:    "id in the ring",
			opts:    []Option{WithReplay(3)},
			from:    func(ids []string) string { return ids[1] },
			wantIDs: func(ids []string) []string { return ids[2:] },
		},
		{
			name:      "no ring by default",
			from:      func(ids []string) string { return ids[0] },
			wantIDs:   func(ids []string) []string { return ids[3:] },
			wantReset: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			b := New[int](tt.opts...)
			ids := publishN(b, 4)

			// Act
			got, open := queued(b.Subscribe(tt.from(ids)).C())

			// Assert
			assert.True(t, open)
			assert.Equal(t, tt.wantIDs(ids), idsOf(got))
			require.NotEmpty(t, got)
			assert.Equal(t, tt.wantReset, got[0].Reset)
		})
	}
}
