package service

import (
	"testing"

	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/alitto/pond/v2"
	"github.com/cucumber/godog"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration"
)

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var (
		executions ExecutionService
		discovery  DiscoveryService
		exec       executor
		parser     *Parser
	)
	app := fx.New(
		fx.Supply(fx.Annotate(noop.NewTracerProvider().Tracer(""), fx.As(new(trace.Tracer)))),
		fx.NopLogger,
		fx.Supply(zap.NewNop(), config.Configuration{}),
		fx.Provide(afero.NewMemMapFs, func() pond.Pool { return pond.NewPool(1) }, func() integration.Initializer { return func(integration.Feature, *godog.ScenarioContext) {} }),
		NewFxOptions(),
		fx.Populate(&executions, &discovery, &exec, &parser),
	)

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, executions)
	assert.NotNil(t, discovery)
	assert.NotNil(t, exec)
	assert.NotNil(t, parser)
}
