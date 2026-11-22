package validate

import (
	"testing"

	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/engine/language"
	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	orchestratormock "github.com/delfimarime/hecate/cli/internal/engine/orchestrator/mock"
	"github.com/delfimarime/hecate/cli/internal/usecase"
)

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var uc usecase.UseCase[Request, *Result]
	app := fx.New(
		fx.Supply(fx.Annotate(noop.NewTracerProvider(), fx.As(new(trace.TracerProvider)))),
		fx.NopLogger,
		fx.Supply(config.Configuration{}),
		fx.Provide(afero.NewMemMapFs, func() orchestrator.Discovery { return &orchestratormock.MockBasedDiscovery{} }),
		language.NewFxOptions(),
		NewFxOptions(),
		fx.Populate(&uc),
	)

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, uc)
}
