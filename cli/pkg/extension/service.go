package extension

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"google.golang.org/grpc"
)

// Option configures what Serve serves.
type Option func(*options)

type options struct {
	services []service
	errs     []error
}

// WithService serves, as the gRPC service name (such as
// "acme.registry.v1.RegistryService"), every operation of extension: each exported
// method with the Operation signature becomes the RPC "/<name>/<method>". extension is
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
}

func newService(name string, t reflect.Type) (service, error) {
	if name == "" {
		return service{}, errors.New("extension: a service needs a name")
	}
	if t == nil {
		return service{}, fmt.Errorf("extension: service %s: no extension type", name)
	}
	s := service{name: name}
	for i := range t.NumMethod() {
		if m := t.Method(i); isOperation(m.Type) {
			s.operations = append(s.operations, m.Name)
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
// Operation signature.
func isOperation(method reflect.Type) bool {
	return method.NumIn() == 3 && method.In(1) == contextType && method.In(2) == requestType &&
		method.NumOut() == 2 && method.Out(0) == responseType && method.Out(1) == errorType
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

// operation calls the operation name of ext with req.
func operation(ctx context.Context, ext Extension, name string, req Request) (Response, error) {
	out := reflect.ValueOf(ext).MethodByName(name).Call([]reflect.Value{reflect.ValueOf(ctx), reflect.ValueOf(req)})
	resp, _ := out[0].Interface().(Response)
	err, _ := out[1].Interface().(error)
	return resp, err
}
