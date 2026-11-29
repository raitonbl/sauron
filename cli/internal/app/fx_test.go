package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

type greeter struct{ name string }

var build = config.BuildInfo{Name: "sauron", Version: "0.0.1-SNAPSHOT"}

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

var noopTracer = fx.Supply(fx.Annotate(noop.NewTracerProvider().Tracer(""), fx.As(new(trace.Tracer))))

func newGreeter() (*greeter, error) { return &greeter{name: "sauron"}, nil }

func TestInvoke(t *testing.T) {
	tests := []struct {
		name       string
		build      func() (*greeter, error)
		onStart    error
		onStop     error
		callErr    error
		wantEvents []string
		wantErr    error
		wantMsg    string
	}{
		{name: "runs the use case between start and stop", build: newGreeter, wantEvents: []string{"start", "call", "stop"}},
		{name: "reports a failing constructor by its own error", build: func() (*greeter, error) { return nil, errBuild }, wantErr: errBuild},
		{name: "stops the application when the use case fails", build: newGreeter, callErr: errCall, wantEvents: []string{"start", "call", "stop"}, wantErr: errCall},
		{name: "a failing start never calls the use case", build: newGreeter, onStart: errHook, wantEvents: []string{"start"}, wantErr: errHook, wantMsg: "start: hook failed"},
		{name: "a failing stop is reported", build: newGreeter, onStop: errHook, wantEvents: []string{"start", "call", "stop"}, wantErr: errHook, wantMsg: "stop: hook failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var events []string
			opts := fx.Options(newGraph(&events, tt.build, tt.onStart, tt.onStop), noopTracer)
			call := func(context.Context, *greeter) error {
				events = append(events, "call")
				return tt.callErr
			}

			// Act
			err := invoke(t.Context(), opts, call)

			// Assert
			assert.Equal(t, tt.wantEvents, events)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
				if errors.Is(err, errBuild) {
					assert.Equal(t, errBuild.Error(), err.Error(), "without fx's trace")
				}
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestInvokeBoundsTheStop(t *testing.T) {
	tests := []struct {
		name string
		call func(cancel context.CancelFunc)
	}{
		{name: "a stop hook that never returns ends with the deadline", call: func(context.CancelFunc) {}},
		{name: "the deadline runs from the stop, not from the command's cancelled ctx", call: func(cancel context.CancelFunc) { cancel() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				release := make(chan struct{})
				defer close(release)
				graph := fx.Options(fx.NopLogger, noopTracer, fx.Provide(func(lc fx.Lifecycle) *greeter {
					lc.Append(fx.StopHook(func() { <-release }))
					return &greeter{}
				}))
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				start := time.Now()

				// Act
				err := invoke(ctx, graph, func(context.Context, *greeter) error {
					tt.call(cancel)
					return nil
				})

				// Assert
				assert.Equal(t, stopTimeout, time.Since(start))
				require.ErrorIs(t, err, context.DeadlineExceeded)
				assert.ErrorContains(t, err, "stop: ")
			})
		})
	}
}

func TestExecute(t *testing.T) {
	const token = "glpat-repository"
	tests := []struct {
		name    string
		cfg     config.Configuration
		callErr error
		wantMsg string
	}{
		{name: "runs the use case between start and stop, on the base graph"},
		{name: "returns the use case's error after stopping", callErr: errCall, wantMsg: "cannot greet"},
		{
			name:    "masks the configuration's credentials in the error it returns",
			cfg:     config.Configuration{Repository: config.Repository{Token: token}},
			callErr: fmt.Errorf("token %s: %w", token, errCall),
			wantMsg: "token ***: cannot greet",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var events []string
			opts := newGraph(&events, newGreeter, nil, nil)
			call := func(context.Context, *greeter) error {
				events = append(events, "call")
				return tt.callErr
			}

			// Act
			err := Execute(t.Context(), build, tt.cfg, call, opts)

			// Assert
			assert.Equal(t, []string{"start", "call", "stop"}, events)
			if tt.callErr != nil {
				require.ErrorIs(t, err, tt.callErr)
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
		})
	}
}

// TestExecuteSuppliesTheMask proves the graph's mask is the one Execute applies: a secret
// added to it while the use case runs is masked in the error Execute returns.
func TestExecuteSuppliesTheMask(t *testing.T) {
	// Arrange
	cfg := config.Configuration{Repository: config.Repository{Token: "glpat-repository"}}
	var masked string

	// Act
	err := Execute(t.Context(), build, cfg, func(_ context.Context, mask *config.SecretMask) error {
		masked = mask.Mask("glpat-repository")
		mask.Add("added-at-run-time")
		return fmt.Errorf("plugin: added-at-run-time: %w", errCall)
	})

	// Assert
	assert.Equal(t, "***", masked)
	require.ErrorIs(t, err, errCall)
	assert.EqualError(t, err, "plugin: ***: cannot greet")
}

func TestExecuteSuppliesTheConfiguration(t *testing.T) {
	// Arrange
	want := config.Configuration{EngineName: "ci", Log: config.Log{Level: "error"}}
	var got config.Configuration

	// Act
	err := Execute(t.Context(), build, want, func(_ context.Context, cfg config.Configuration) error {
		got = cfg
		return nil
	})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestExecuteProvidesTheTracedClient(t *testing.T) {
	// Arrange
	var client *http.Client

	// Act
	err := Execute(t.Context(), build, config.Configuration{Log: config.Log{Level: "error"}}, func(_ context.Context, c *http.Client) error {
		client = c
		return nil
	})

	// Assert
	require.NoError(t, err)
	assert.IsType(t, &otelhttp.Transport{}, client.Transport)
}

func TestWithGlobalPool(t *testing.T) {
	// Arrange
	global := pond.NewPool(0)
	t.Cleanup(global.StopAndWait)
	scenarios, plugins, suites := global.NewSubpool(1), global.NewSubpool(1), global.NewSubpool(0)
	var got pools
	app := newPoolGraph(t, config.Configuration{Concurrency: 1}, &got, WithGlobalPool(global, scenarios, plugins, suites))

	// Act
	app.RequireStart()
	app.RequireStop()

	// Assert
	assert.Same(t, global, got.Global)
	assert.Same(t, scenarios, got.Scenarios)
	assert.Same(t, plugins, got.Plugins)
	assert.Same(t, suites, got.Suites)
	assert.False(t, global.Stopped(), "a tree given to the graph outlives it")
	assert.NoError(t, scenarios.Go(func() {}))
}
