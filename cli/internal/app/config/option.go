package config

// Option names a source of the configuration beyond the defaults and the
// <envPrefix>_* environment.
type Option func(*options)

type options struct {
	file       string
	overrides  []string
	engine     string
	parameters []string
}

// WithFile reads the configuration file at path; an empty path reads none.
func WithFile(path string) Option {
	return func(o *options) { o.file = path }
}

// WithOverrides applies key=value overrides above every other source.
func WithOverrides(overrides ...string) Option {
	return func(o *options) { o.overrides = append(o.overrides, overrides...) }
}

// WithEngine names the engine the scenarios run on, over the one marked default; an
// empty name keeps the default.
func WithEngine(name string) Option {
	return func(o *options) { o.engine = name }
}

// WithParameters gives test parameters as name=value, over the <envPrefix>_PARAMETER_*
// environment.
func WithParameters(parameters ...string) Option {
	return func(o *options) { o.parameters = append(o.parameters, parameters...) }
}
