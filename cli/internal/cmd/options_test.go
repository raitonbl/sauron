package cmd

import (
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWithDrain(t *testing.T) {
	tests := []struct {
		name      string
		opts      func(closed <-chan struct{}, flag *atomic.Bool) []Option
		wantDrain func(closed <-chan struct{}, flag *atomic.Bool) *drain
	}{
		{
			name:      "no option, no drain",
			opts:      func(<-chan struct{}, *atomic.Bool) []Option { return nil },
			wantDrain: func(<-chan struct{}, *atomic.Bool) *drain { return nil },
		},
		{
			name: "the drain carries the channel and the flag",
			opts: func(closed <-chan struct{}, flag *atomic.Bool) []Option {
				return []Option{WithDrain(closed, flag)}
			},
			wantDrain: func(closed <-chan struct{}, flag *atomic.Bool) *drain {
				return &drain{closed: closed, termDrains: flag}
			},
		},
		{
			name: "a nil flag is kept nil",
			opts: func(closed <-chan struct{}, _ *atomic.Bool) []Option {
				return []Option{WithDrain(closed, nil)}
			},
			wantDrain: func(closed <-chan struct{}, _ *atomic.Bool) *drain {
				return &drain{closed: closed}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			closed := make(chan struct{})
			var flag atomic.Bool

			// Act
			got := newOptions(tt.opts(closed, &flag))

			// Assert
			assert.Equal(t, tt.wantDrain(closed, &flag), got.drain)
		})
	}
}

func TestNewOptions(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "one drain for every reader"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			o := newOptions([]Option{WithDrain(make(chan struct{}), nil)})

			// Act
			o2 := o
			o.drain.running.Store(true)

			// Assert
			assert.Same(t, o.drain, o2.drain)
			assert.True(t, o2.drain.running.Load())
		})
	}
}
