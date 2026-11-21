package extension

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"google.golang.org/grpc"

	"github.com/delfimarime/hecate/cli/pkg/kit/notation"
)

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
// string type, a list to a slice). Capabilities checks those parameters against each
// sentence the operation declares. extension is
// a nil pointer of the type Factory.New returns, such as (*Registry)(nil); gRPC services
// are registered when the plugin starts, before Configure builds the instance.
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

// service is one gRPC service of operations.
type service struct {
	name       string
	operations []string
	// params are each operation's parameters after the Request, none for the Operation
	// signature itself.
	params map[string][]reflect.Type
}

func newService(name string, t reflect.Type) (service, error) {
	if name == "" {
		return service{}, errors.New("extension: a service needs a name")
	}
	if t == nil {
		return service{}, fmt.Errorf("extension: service %s: no extension type", name)
	}
	s := service{name: name, params: map[string][]reflect.Type{}}
	for m := range t.Methods() {
		if isOperation(m.Type) {
			s.operations = append(s.operations, m.Name)
			s.params[m.Name] = paramsOf(m.Type)
		}
	}
	if len(s.operations) == 0 {
		return service{}, fmt.Errorf("extension: service %s: %v has no operation", name, t)
	}
	return s, nil
}

var (
	contextType  = reflect.TypeFor[context.Context]()
	requestType  = reflect.TypeFor[Request]()
	responseType = reflect.TypeFor[Response]()
	errorType    = reflect.TypeFor[error]()
)

// isOperation tells whether method, a method's type with its receiver first, has the
// Operation signature, with or without parameters after the Request.
func isOperation(method reflect.Type) bool {
	return method.NumIn() >= 3 && method.In(1) == contextType && method.In(2) == requestType &&
		method.NumOut() == 2 && method.Out(0) == responseType && method.Out(1) == errorType
}

// paramsOf are the parameters of the operation method after its Request.
func paramsOf(method reflect.Type) []reflect.Type {
	var out []reflect.Type
	for i := 3; i < method.NumIn(); i++ {
		out = append(out, method.In(i))
	}
	return out
}

// accepts tells whether the operation at path, if s serves it, takes the values of the
// sentence pattern declares.
func (s service) accepts(path, pattern string) error {
	name, ok := strings.CutPrefix(path, "/"+s.name+"/")
	params, served := s.params[name]
	if !ok || !served || len(params) == 0 {
		return nil
	}
	d, err := notation.Parse(pattern)
	if err != nil {
		return fmt.Errorf("extension: operation %s: %w", path, err)
	}
	if err := d.Accepts(params); err != nil {
		return fmt.Errorf("extension: operation %s: %w", path, err)
	}
	return nil
}

// check tells whether ext, built by a Factory, has every operation of s.
func (s service) check(ext Extension) error {
	t := reflect.TypeOf(ext)
	for _, name := range s.operations {
		m, ok := t.MethodByName(name)
		if !ok || !isOperation(m.Type) {
			return fmt.Errorf("extension: %v has no operation %s of service %s", t, name, s.name)
		}
	}
	return nil
}

// desc is the gRPC description of s, whose handlers call the operations of the
// Extension srv serves.
func (s service) desc(srv *grpcServer) *grpc.ServiceDesc {
	d := &grpc.ServiceDesc{ServiceName: s.name, HandlerType: (*any)(nil)}
	for _, name := range s.operations {
		d.Methods = append(d.Methods, grpc.MethodDesc{MethodName: name, Handler: srv.handler("/"+s.name+"/"+name, name)})
	}
	return d
}

// operation calls the operation name of ext with req, and with each of its arguments
// when the operation takes them as parameters.
func operation(ctx context.Context, ext Extension, name string, req Request) (Response, error) {
	m := reflect.ValueOf(ext).MethodByName(name)
	in := []reflect.Value{reflect.ValueOf(ctx), reflect.ValueOf(req)}
	if params := m.Type().NumIn() - 2; params > 0 {
		if len(req.Arguments) != params {
			return Response{}, fmt.Errorf("extension: operation %s takes %d values, got %d", name, params, len(req.Arguments))
		}
		for i, v := range req.Arguments {
			arg, err := notation.Convert(v, m.Type().In(i+2))
			if err != nil {
				return Response{}, fmt.Errorf("extension: operation %s, value %d: %w", name, i, err)
			}
			in = append(in, arg)
		}
	}
	out := m.Call(in)
	resp, _ := out[0].Interface().(Response)
	err, _ := out[1].Interface().(error)
	return resp, err
}
