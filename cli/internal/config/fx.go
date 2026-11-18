package config

import (
	"github.com/spf13/afero"
	"go.uber.org/fx"
)

// NewFxOptions supplies the build and provides the Configuration, loaded from the
// sources opts name and read from the graph's afero.Fs. The Configuration is always
// loaded, even when nothing in the graph needs it, so a bad file or override fails
// every command.
func NewFxOptions(build BuildInfo, opts ...Option) fx.Option {
	return fx.Options(
		fx.Supply(build),
		fx.Provide(func(build BuildInfo, fs afero.Fs) (Configuration, error) {
			return load(fs, build.EnvPrefix(), opts...)
		}),
		fx.Invoke(func(Configuration) {}),
	)
}
