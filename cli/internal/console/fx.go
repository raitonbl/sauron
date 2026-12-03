// Package console is the web app: its server, the REST API and the use cases that join the other modules for it.
package console

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/console/usecase"
	"github.com/raitonbl/sauron/cli/internal/console/web"
)

func NewFxOption() fx.Option {
	return fx.Options(
		usecase.NewFxOption(),
		web.NewFxOption(),
		fx.Provide(newWebMask, newWebConfig),
	)
}

func newWebMask(m *config.SecretMask) web.MaskSecrets {
	return m.Mask
}

func newWebConfig(cfg config.Configuration) web.Config {
	return web.Config{Port: cfg.Web.Port}
}
