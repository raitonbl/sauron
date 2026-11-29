package server

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

func fixtureOptions() fx.Option {
	return fx.Options(
		fx.NopLogger,
		fx.Supply(Mask(testMask), zap.NewNop()),
		useCaseOptions(),
	)
}

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var srv *Server
	app := fx.New(NewFxOptions(), fixtureOptions(), fx.Populate(&srv))
	require.NoError(t, app.Err())

	// Act
	startErr := app.Start(t.Context())
	url := srv.URL()
	stopErr := app.Stop(t.Context())

	// Assert
	assert.NoError(t, fx.ValidateApp(NewFxOptions(), fixtureOptions(), fx.Populate(&srv)))
	assert.NoError(t, startErr)
	assert.NotEmpty(t, url)
	assert.NoError(t, stopErr)
}
