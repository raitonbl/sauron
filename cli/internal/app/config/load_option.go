package config

type Option func(*options)

type options struct {
	file       string
	overrides  []string
	engine     string
	parameters []string
	// concurrency is nil when the run gives none.
	concurrency *int
}

func WithFile(path string) Option {
	return func(o *options) { o.file = path }
}

func WithOverrides(overrides ...string) Option {
	return func(o *options) { o.overrides = append(o.overrides, overrides...) }
}

func WithEngine(name string) Option {
	return func(o *options) { o.engine = name }
}

func WithParameters(parameters ...string) Option {
	return func(o *options) { o.parameters = append(o.parameters, parameters...) }
}

// WithConcurrency is the most scenarios the run executes at once; Load refuses it below 1 or above MaxConcurrency.
func WithConcurrency(n int) Option {
	return func(o *options) { o.concurrency = &n }
}
