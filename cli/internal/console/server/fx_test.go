package server

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/console/server/mcp"
)

func fixtureOptions() fx.Option {
	return fx.Options(
		fx.NopLogger,
		fx.Supply(MaskSecrets(testMask), zap.NewNop(), Config{}, mcp.Config{Mask: testMask}),
		mcp.NewFxOption(),
		useCaseOptions(),
	)
}

func TestNewFxOption(t *testing.T) {
	// Arrange
	var srv *Server
	app := fx.New(NewFxOption(), fixtureOptions(), fx.Populate(&srv))
	require.NoError(t, app.Err())

	// Act
	startErr := app.Start(t.Context())
	url := srv.URL()
	stopErr := app.Stop(t.Context())

	// Assert
	assert.NoError(t, fx.ValidateApp(NewFxOption(), fixtureOptions(), fx.Populate(&srv)))
	assert.NoError(t, startErr)
	assert.NotEmpty(t, url)
	assert.NoError(t, stopErr)
}
