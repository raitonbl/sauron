package main

import (
	"context"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func closed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func TestEscalatingSignals(t *testing.T) {
	tests := []struct {
		name          string
		signals       []os.Signal
		cancelParent  bool
		termDrains    bool
		wantDrained   bool
		wantCancelled bool
	}{
		{name: "no signal neither drains nor cancels"},
		{name: "a first SIGINT drains and keeps the ctx alive", signals: []os.Signal{os.Interrupt}, wantDrained: true},
		{name: "a second SIGINT cancels", signals: []os.Signal{os.Interrupt, os.Interrupt}, wantDrained: true, wantCancelled: true},
		{name: "SIGTERM cancels at once, without a drain", signals: []os.Signal{syscall.SIGTERM}, wantCancelled: true},
		{name: "SIGTERM while draining cancels", signals: []os.Signal{os.Interrupt, syscall.SIGTERM}, wantDrained: true, wantCancelled: true},
		{name: "the parent's cancel cancels, without a drain", cancelParent: true, wantCancelled: true},
		{name: "SIGTERM drains like a first SIGINT", signals: []os.Signal{syscall.SIGTERM}, termDrains: true, wantDrained: true},
		{name: "SIGTERM then SIGTERM cancels", signals: []os.Signal{syscall.SIGTERM, syscall.SIGTERM}, termDrains: true, wantDrained: true, wantCancelled: true},
		{name: "SIGTERM then SIGINT cancels", signals: []os.Signal{syscall.SIGTERM, os.Interrupt}, termDrains: true, wantDrained: true, wantCancelled: true},
		{name: "SIGINT then SIGTERM cancels", signals: []os.Signal{os.Interrupt, syscall.SIGTERM}, termDrains: true, wantDrained: true, wantCancelled: true},
		{name: "SIGTERM still cancels at once without termDrains", signals: []os.Signal{syscall.SIGTERM}, wantCancelled: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				parent, cancel := context.WithCancel(t.Context())
				defer cancel()
				signals := make(chan os.Signal, 1)
				var termDrains atomic.Bool
				termDrains.Store(tt.termDrains)
				ctx, drain := escalate(parent, signals, &termDrains)

				// Act
				for _, s := range tt.signals {
					signals <- s
					synctest.Wait()
				}
				if tt.cancelParent {
					cancel()
					synctest.Wait()
				}

				// Assert
				assert.Equal(t, tt.wantDrained, closed(drain), "drained")
				assert.Equal(t, tt.wantCancelled, ctx.Err() != nil, "cancelled")
			})
		})
	}
}

// TestEscalatingSignalsListens sends the process a real SIGTERM, which escalatingSignals turns
// into a cancel without a drain.
func TestEscalatingSignalsListens(t *testing.T) {
	// Arrange
	ctx, drain := escalatingSignals(t.Context(), nil, syscall.SIGTERM)

	// Act
	require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))

	// Assert
	<-ctx.Done()
	assert.False(t, closed(drain), "drained")
}
