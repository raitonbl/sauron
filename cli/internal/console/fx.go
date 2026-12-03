// Package console is the web app: its server, the REST API and the use cases that join the other modules for it.
package console

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/console/server"
	"github.com/raitonbl/sauron/cli/internal/console/server/mcp"
	"github.com/raitonbl/sauron/cli/internal/console/usecase"
)

func NewFxOption() fx.Option {
	return fx.Options(
		usecase.NewFxOption(),
		server.NewFxOption(),
		mcp.NewFxOption(),
		fx.Provide(newWebMask, newWebConfig, newMCPConfig),
	)
}

func newWebMask(m *config.SecretMask) server.MaskSecrets {
	return m.Mask
}

func newWebConfig(cfg config.Configuration) server.Config {
	return server.Config{Port: cfg.Web.Port}
}

func newMCPConfig(build config.BuildInfo, m *config.SecretMask) mcp.Config {
	return mcp.Config{Name: build.Name, Version: build.Version, Mask: m.Mask}
}
