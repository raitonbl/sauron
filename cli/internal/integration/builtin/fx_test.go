package builtin

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration/builtin/process"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
)

func newApp(cfg config.Configuration, opts ...fx.Option) *fx.App {
	return fx.New(append([]fx.Option{
		fx.NopLogger,
		fx.Supply(cfg, config.BuildInfo{Name: "sauron"}, &http.Client{}, new(process.Groups), zap.NewNop()),
		NewFxOption(),
	}, opts...)...)
}

func TestNewFxOptionProvidesTheFactories(t *testing.T) {
	// Arrange
	var drivers DriverFactory
	var tools ToolkitFactory
	cfg := config.Configuration{Repository: config.Repository{Kind: config.KindGitLab, URL: "https://gitlab.local", Token: "t"}}

	// Act
	app := newApp(cfg, fx.Populate(&drivers, &tools))

	// Assert
	require.NoError(t, app.Err())
	s := openState(t)
	d := drivers(s)
	assert.NotNil(t, d)
	assert.IsType(t, &toolkit{}, tools(workspace.New(s, workspace.Options{}), s, s, d))
}

func TestNewFxOptionFailsWhenTheDriverCannotBeBuilt(t *testing.T) {
	// Arrange
	var drivers DriverFactory
	cfg := config.Configuration{}

	// Act
	app := newApp(cfg, fx.Populate(&drivers))

	// Assert
	assert.ErrorIs(t, app.Err(), errNoRepository)
}
