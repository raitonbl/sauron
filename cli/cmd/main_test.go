package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/cmd"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
)

func TestExitStatus(t *testing.T) {
	usage := func(t *testing.T) error { return executeRoot(t, io.Discard, "--no-such-flag") }
	errored := func(t *testing.T) error {
		_, out := io.Pipe()
		require.NoError(t, out.Close())
		return executeRoot(t, out, "version")
	}
	failed := func(t *testing.T) error {
		return executeRoot(t, io.Discard, "check", "--config", filepath.Join(t.TempDir(), "absent.yaml"), "-d", "x")
	}
	unreachable := func(*testing.T) error {
		return fmt.Errorf("get: %w", &client.UnreachableError{Server: "http://127.0.0.1:1", Err: errors.New("connection refused")})
	}
	refused := func(*testing.T) error {
		return &client.APIError{Status: http.StatusNotFound, Reason: "no such execution"}
	}
	serverFailed := func(*testing.T) error {
		return &client.APIError{Status: http.StatusInternalServerError, Reason: "boom"}
	}
	tests := []struct {
		name      string
		err       func(t *testing.T) error
		signalled bool
		want      int
	}{
		{name: "success", err: func(*testing.T) error { return nil }, want: 0},
		{name: "a command that could not do its work", err: errored, want: 2},
		{name: "a configuration that does not load", err: failed, want: 2},
		{name: "a flag that does not exist", err: usage, want: 64},
		{name: "a server that does not answer", err: unreachable, want: 69},
		{name: "a refusal of the server", err: refused, want: 1},
		{name: "a server that failed", err: serverFailed, want: 2},
		{name: "a signal, every finished scenario passed", err: func(*testing.T) error { return nil }, signalled: true, want: 130},
		{name: "a signal and an error", err: errored, signalled: true, want: 130},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			err := tt.err(t)

			// Act
			got := exitStatus(err, tt.signalled)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSignalled(t *testing.T) {
	live := func(t *testing.T) context.Context { return t.Context() }
	ended := func(t *testing.T) context.Context {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		return ctx
	}
	open := func() <-chan struct{} { return make(chan struct{}) }
	shut := func() <-chan struct{} {
		ch := make(chan struct{})
		close(ch)
		return ch
	}
	tests := []struct {
		name  string
		ctx   func(t *testing.T) context.Context
		drain func() <-chan struct{}
		want  bool
	}{
		{name: "a live ctx and an open drain", ctx: live, drain: open, want: false},
		{name: "an ended ctx", ctx: ended, drain: open, want: true},
		{name: "a closed drain", ctx: live, drain: shut, want: true},
		{name: "an ended ctx and a closed drain", ctx: ended, drain: shut, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ctx, drain := tt.ctx(t), tt.drain()

			// Act
			got := signalled(ctx, drain)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func executeRoot(t *testing.T, out io.Writer, args ...string) error {
	t.Helper()
	root := cmd.New("sauron", "dev", "none")
	root.SetOut(out)
	root.SetErr(io.Discard)
	root.SetArgs(args)
	return root.ExecuteContext(t.Context())
}
