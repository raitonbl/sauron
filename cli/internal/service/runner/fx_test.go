package runner

import (
	"testing"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var graph struct {
		fx.In
		Runner      service.Runner
		SuiteRunner suiteRunner `optional:"true"`
	}
	app := fx.New(
		fx.NopLogger,
		fx.Supply(zap.NewNop(), config.BuildInfo{}, config.Configuration{}, config.NewSecretMask(config.Configuration{})),
		fx.Provide(
			func() trace.Tracer { return noopTracer },
			func() service.FeatureParser { return &servicemock.MockBasedFeatureParser{} },
			func() service.DiscoveryService { return &servicemock.MockBasedDiscoveryService{} },
			func() service.PluginService { return &servicemock.MockBasedPluginService{} },
			func() service.ScenarioInitializer { return (&servicemock.MockBasedScenarioInitializer{}).Initialize },
			fx.Annotate(func(global pond.Pool) pond.Pool { return global.NewSubpool(1) }, fx.ParamTags(`name:"global"`), fx.ResultTags(`name:"scenarios"`)),
			fx.Annotate(func(global pond.Pool) pond.Pool { return global.NewSubpool(0) }, fx.ParamTags(`name:"global"`), fx.ResultTags(`name:"suites"`)),
			fx.Annotate(newGlobal, fx.ResultTags(`name:"global"`)),
		),
		telemetry.WithTracing(),
		NewFxOptions(),
		fx.Populate(&graph),
	)

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, graph.Runner)
	assert.Nil(t, graph.SuiteRunner)
}
