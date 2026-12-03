package runner

import (
	"testing"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

func TestNewFxOption(t *testing.T) {
	// Arrange
	var graph struct {
		fx.In
		Runner      service.Runner
		SuiteRunner suiteRunner `optional:"true"`
	}
	app := fx.New(
		fx.NopLogger,
		fx.Supply(config.BuildInfo{}, config.Configuration{}, config.NewSecretMask(config.Configuration{})),
		fx.Provide(
			func() service.FeatureParser { return &servicemock.MockBasedFeatureParser{} },
			func() service.DiscoveryService { return &servicemock.MockBasedDiscoveryService{} },
			func() service.PluginService { return &servicemock.MockBasedPluginService{} },
			func() service.ScenarioInitializer { return (&servicemock.MockBasedScenarioInitializer{}).Initialize },
			fx.Annotate(func(appPondPool pond.Pool) pond.Pool { return appPondPool.NewSubpool(1) }, fx.ParamTags(`name:"appPondPool"`), fx.ResultTags(`name:"scenarioPondPool"`)),
			fx.Annotate(func(appPondPool pond.Pool) pond.Pool { return appPondPool.NewSubpool(0) }, fx.ParamTags(`name:"appPondPool"`), fx.ResultTags(`name:"suitePondPool"`)),
			fx.Annotate(newAppPondPool, fx.ResultTags(`name:"appPondPool"`)),
		),
		telemetry.NewFxOption(telemetry.WithTracing()),
		NewFxOption(),
		fx.Populate(&graph),
	)

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, graph.Runner)
	assert.Nil(t, graph.SuiteRunner)
}
