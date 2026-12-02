package discovery

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

func TestNewFxOption(t *testing.T) {
	// Arrange
	var (
		discovery service.DiscoveryService
		parser    service.FeatureParser
	)
	app := fx.New(
		fx.Supply(fx.Annotate(noop.NewTracerProvider().Tracer(""), fx.As(new(trace.Tracer)))),
		fx.NopLogger,
		NewFxOption(),
		fx.Populate(&discovery, &parser),
	)

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, discovery)
	assert.NotNil(t, parser)
}
