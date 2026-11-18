package cmd

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
)

type greeter struct{ name string }

func TestInvoke(t *testing.T) {
	errBuild := errors.New("cannot build the greeter")
	errCall := errors.New("cannot greet")
	tests := []struct {
		name    string
		provide any
		fn      func(context.Context, *greeter) (string, error)
		want    string
		wantErr error
	}{
		{
			name:    "returns the response of the use case",
			provide: func() *greeter { return &greeter{name: "hecate"} },
			fn:      func(_ context.Context, g *greeter) (string, error) { return "hello " + g.name, nil },
			want:    "hello hecate",
		},
		{
			name:    "reports a failing constructor by its own error",
			provide: func() (*greeter, error) { return nil, errBuild },
			fn:      func(context.Context, *greeter) (string, error) { return "unreachable", nil },
			wantErr: errBuild,
		},
		{
			name:    "returns the use case's error",
			provide: func() *greeter { return &greeter{} },
			fn:      func(context.Context, *greeter) (string, error) { return "", errCall },
			wantErr: errCall,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Invoke(t.Context(), fx.Options(fx.NopLogger, fx.Provide(tt.provide)), tt.fn)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				if errors.Is(tt.wantErr, errBuild) {
					assert.Equal(t, errBuild.Error(), err.Error())
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestExecuteStartsAndStopsTheApplication(t *testing.T) {
	errCall := errors.New("cannot greet")
	for _, fnErr := range []error{nil, errCall} {
		var events []string
		opts := fx.Options(
			fx.NopLogger,
			fx.Provide(func(lc fx.Lifecycle) *greeter {
				lc.Append(fx.StartStopHook(
					func() { events = append(events, "start") },
					func() { events = append(events, "stop") },
				))
				return &greeter{}
			}),
		)

		err := Execute(t.Context(), opts, func(context.Context, *greeter) error {
			events = append(events, "execute")
			return fnErr
		})

		assert.ErrorIs(t, err, fnErr)
		assert.Equal(t, []string{"start", "execute", "stop"}, events)
	}
}
