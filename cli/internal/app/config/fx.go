package config

import (
	"github.com/spf13/afero"
	"go.uber.org/fx"
)

// sources are the Options a graph's Configuration is loaded from.
type sources []Option

// NewFxOptions provides the Configuration, loaded from the graph's BuildInfo, the
// sources WithSources supplies (none without it) and the graph's afero.Fs. It is
// always loaded, even when nothing in the graph needs it, so a bad file or override
// fails every command.
func NewFxOptions() fx.Option {
	return fx.Options(
		fx.Provide(func(in struct {
			fx.In
			Build   BuildInfo
			Fs      afero.Fs
			Sources sources `optional:"true"`
		}) (Configuration, error) {
			return load(in.Fs, in.Build.EnvPrefix(), in.Sources...)
		}),
		fx.Invoke(func(Configuration) {}),
	)
}

// WithSources supplies the sources the Configuration is loaded from, in order. A graph
// takes it once.
func WithSources(opts ...Option) fx.Option {
	return fx.Supply(sources(opts))
}
