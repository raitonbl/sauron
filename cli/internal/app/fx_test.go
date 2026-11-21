package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/app/config"
)

type greeter struct{ name string }

var build = config.BuildInfo{Name: "hecate", Version: "0.0.1-SNAPSHOT"}

var (
	errBuild = errors.New("cannot build the greeter")
	errHook  = errors.New("hook failed")
	errCall  = errors.New("cannot greet")
)

// newGraph provides a greeter built by build, whose lifecycle hooks answer onStart and
// onStop and record themselves in events.
func newGraph(events *[]string, build func() (*greeter, error), onStart, onStop error) fx.Option {
	return fx.Options(fx.NopLogger, fx.Provide(func(lc fx.Lifecycle) (*greeter, error) {
		lc.Append(fx.Hook{
			OnStart: func(context.Context) error { *events = append(*events, "start"); return onStart },
			OnStop:  func(context.Context) error { *events = append(*events, "stop"); return onStop },
		})
		return build()
	}))
}

func newGreeter() (*greeter, error) { return &greeter{name: "hecate"}, nil }

func TestInvoke(t *testing.T) {
	tests := []struct {
		name       string
		build      func() (*greeter, error)
		onStart    error
		onStop     error
		callErr    error
		want       string
		wantEvents []string
		wantErr    string
	}{
		{name: "returns the use case's response", build: newGreeter, want: "hello hecate", wantEvents: []string{"start", "call", "stop"}},
		{name: "reports a failing constructor by its own error", build: func() (*greeter, error) { return nil, errBuild }, wantErr: errBuild.Error()},
		{name: "stops the application when the use case fails", build: newGreeter, callErr: errCall, wantEvents: []string{"start", "call", "stop"}, wantErr: errCall.Error()},
		{name: "a failing start never calls the use case", build: newGreeter, onStart: errHook, wantEvents: []string{"start"}, wantErr: "start: hook failed"},
		{name: "a failing stop is reported", build: newGreeter, onStop: errHook, wantEvents: []string{"start", "call", "stop"}, wantErr: "stop: hook failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var events []string
			opts := newGraph(&events, tt.build, tt.onStart, tt.onStop)
			call := func(_ context.Context, g *greeter) (string, error) {
				events = append(events, "call")
				return "hello " + g.name, tt.callErr
			}

			// Act
			got, err := invoke(t.Context(), opts, call)

			// Assert
			assert.Equal(t, tt.wantEvents, events)
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				if errors.Is(err, errBuild) {
					assert.Equal(t, errBuild.Error(), err.Error(), "without fx's trace")
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestExecute(t *testing.T) {
	tests := []struct {
		name    string
		callErr error
	}{
		{name: "runs the use case between start and stop, on the base graph"},
		{name: "returns the use case's error after stopping", callErr: errCall},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("HECATE_LOG_LEVEL", "error")
			var events []string
			opts := newGraph(&events, newGreeter, nil, nil)
			call := func(context.Context, *greeter) error {
				events = append(events, "call")
				return tt.callErr
			}

			// Act
			err := Execute(t.Context(), build, call, opts)

			// Assert
			assert.ErrorIs(t, err, tt.callErr)
			assert.Equal(t, []string{"start", "call", "stop"}, events)
		})
	}
}
