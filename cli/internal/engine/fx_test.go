package engine

import (
	"testing"

	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/engine/executor"
	"github.com/delfimarime/hecate/cli/internal/engine/language"
	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
)

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var (
		orch      orchestrator.Orchestrator
		discovery orchestrator.Discovery
		exec      executor.Executor
		parser    *language.Parser
	)
	app := fx.New(
		fx.Supply(fx.Annotate(noop.NewTracerProvider(), fx.As(new(trace.TracerProvider)))),
		fx.NopLogger,
		fx.Supply(zap.NewNop(), config.Configuration{}),
		fx.Provide(afero.NewMemMapFs),
		NewFxOptions(),
		fx.Populate(&orch, &discovery, &exec, &parser),
	)

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, orch)
	assert.NotNil(t, discovery)
	assert.NotNil(t, exec)
	assert.NotNil(t, parser)
}
