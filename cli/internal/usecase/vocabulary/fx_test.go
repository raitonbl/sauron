package vocabulary

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/app/telemetry"
	"github.com/delfimarime/hecate/cli/internal/usecase"
)

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var uc usecase.UseCase[Request, *Result]
	app := fx.New(
		fx.NopLogger,
		fx.Supply(fx.Annotate(noop.NewTracerProvider(), fx.As(new(trace.TracerProvider)))),
		fx.Supply(build, argo, zap.NewNop()),
		fx.Provide(func() telemetry.Relay { return nil }),
		NewFxOptions(),
		fx.Populate(&uc),
	)
	require.NoError(t, app.Start(t.Context()))
	t.Cleanup(func() { assert.NoError(t, app.Stop(context.WithoutCancel(t.Context()))) })

	// Act
	got, err := uc.Execute(t.Context(), Request{})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, Metadata{CLI: CLI{Version: "1.0.0", Hash: "0123abc"}, Repository: "github", Engine: "argo"}, got.Metadata)
}
