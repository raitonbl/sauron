package server

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

func provide[T any](v T) fx.Option {
	return fx.Provide(func() T { return v })
}

func fixtureOptions() fx.Option {
	uc := newFixture()
	return fx.Options(
		fx.NopLogger,
		fx.Supply(Mask(testMask), zap.NewNop()),
		provide(uc.GetInfo), provide(uc.GetConfiguration), provide(uc.ListPlugins), provide(uc.Vocabulary),
		provide(uc.Validate), provide(uc.ListExecutions), provide(uc.CreateExecution), provide(uc.GetExecution),
		provide(uc.CancelExecution), provide(uc.DeleteExecution), provide(uc.ListFeatures), provide(uc.ListScenarios),
		provide(uc.GetScenario), provide(uc.ReadScenarioLog), provide(uc.ReadScenarioTrace), provide(uc.SubscribeEvents),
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
