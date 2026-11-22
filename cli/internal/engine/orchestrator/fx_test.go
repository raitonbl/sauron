package orchestrator

import (
	"testing"

	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/engine/executor"
	executormock "github.com/delfimarime/hecate/cli/internal/engine/executor/mock"
	"github.com/delfimarime/hecate/cli/internal/engine/language"
)

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var (
		orch      Orchestrator
		discovery Discovery
	)
	app := fx.New(
		fx.Supply(fx.Annotate(noop.NewTracerProvider(), fx.As(new(trace.TracerProvider)))),
		fx.NopLogger,
		fx.Provide(afero.NewMemMapFs, func() executor.Executor { return &executormock.MockBasedExecutor{} }),
		fx.Supply(config.Configuration{}),
		language.NewFxOptions(),
		NewFxOptions(),
		fx.Populate(&orch, &discovery),
	)

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, orch)
	assert.NotNil(t, discovery)
}
