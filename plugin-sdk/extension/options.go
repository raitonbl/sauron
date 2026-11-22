package extension

import "reflect"

// Option configures what Serve serves.
type Option func(*options)

type options struct {
	services []service
	errs     []error
}

// WithService serves, as the gRPC service name (such as
// "acme.registry.v1.RegistryService"), every operation of extension: each exported
// method with the Operation signature becomes the RPC "/<name>/<method>". An operation
// may also take the sentence's values as parameters after the Request, such as
//
//	func (r *Registry) ImageShouldExist(ctx context.Context, req Request, image string, max Size) (Response, error)
//
// each converted from its placeholder's type (an int64 to an int, a string to a named
// string type, a text to a Glob or a *regexp.Regexp, a list to a slice). Serve checks
// those parameters against each sentence of the Factory's Capabilities that names the
// operation. extension is a nil pointer of the type Factory.New returns, such as
// (*Registry)(nil); gRPC services are registered when the plugin starts, before
// Configure builds the instance.
func WithService(name string, extension Extension) Option {
	return func(o *options) {
		s, err := newService(name, reflect.TypeOf(extension))
		if err != nil {
			o.errs = append(o.errs, err)
			return
		}
		o.services = append(o.services, s)
	}
}
