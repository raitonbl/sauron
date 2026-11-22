package extension

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// registry is an extension with one operation, as a plugin author writes it.
type registry struct {
	MockBasedExtension
}

func (r *registry) ImageShouldExist(ctx context.Context, req Request) (Response, error) {
	args := r.Called(ctx, req)
	resp, _ := args.Get(0).(Response)
	return resp, args.Error(1)
}

// Neither of these is an operation: the signature differs.
func (r *registry) Name() string                                      { return "registry" }
func (r *registry) Tag(_ context.Context, _ string) (Response, error) { return Response{}, nil }

func registryService(t *testing.T) service {
	t.Helper()
	s, err := newService("acme.registry.v1.RegistryService", reflect.TypeFor[*registry]())
	require.NoError(t, err)
	return s
}

func TestWithService(t *testing.T) {
	tests := []struct {
		name    string
		service string
		ext     Extension
		want    []string
		wantErr bool
	}{
		{name: "the type's operations, nothing else", service: "acme.registry.v1.RegistryService", ext: (*registry)(nil), want: []string{"ImageShouldExist"}},
		{name: "no name", ext: (*registry)(nil), wantErr: true},
		{name: "no type", service: "acme.registry.v1.RegistryService", wantErr: true},
		{name: "a type without operations", service: "acme.registry.v1.RegistryService", ext: (*MockBasedExtension)(nil), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var o options

			// Act
			WithService(tt.service, tt.ext)(&o)

			// Assert
			if tt.wantErr {
				assert.NotEmpty(t, o.errs)
				assert.Empty(t, o.services)
				return
			}
			require.Empty(t, o.errs)
			require.Len(t, o.services, 1)
			assert.Equal(t, tt.service, o.services[0].name)
			assert.Equal(t, tt.want, o.services[0].operations)
		})
	}
}

func TestServiceCheck(t *testing.T) {
	tests := []struct {
		name    string
		ext     Extension
		wantErr bool
	}{
		{name: "an extension with the operations", ext: &registry{}},
		{name: "an extension without them", ext: &MockBasedExtension{}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := registryService(t)

			// Act
			err := s.check(tt.ext)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestServiceDesc(t *testing.T) {
	tests := []struct {
		name string
		want []string
	}{
		{name: "one method per operation", want: []string{"ImageShouldExist"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := registryService(t)

			// Act
			d := s.desc(&grpcServer{})

			// Assert
			assert.Equal(t, "acme.registry.v1.RegistryService", d.ServiceName)
			var got []string
			for _, m := range d.Methods {
				got = append(got, m.MethodName)
				assert.NotNil(t, m.Handler)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestOperation(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*registry)
		want    Response
		wantErr error
	}{
		{
			name: "the operation's response",
			setup: func(r *registry) {
				r.On("ImageShouldExist", mock.Anything, Request{Method: imagePath}).Return(Response{Error: errors.New("no such image")}, nil)
			},
			want: Response{Error: errors.New("no such image")},
		},
		{
			name:    "the operation's error",
			setup:   func(r *registry) { r.On("ImageShouldExist", mock.Anything, mock.Anything).Return(Response{}, errBoom) },
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := &registry{}
			tt.setup(r)

			// Act
			got, err := operation(t.Context(), r, "ImageShouldExist", Request{Method: imagePath})

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

// sizes is an extension whose operation takes the sentence's values as parameters.
type sizes struct {
	MockBasedExtension
}

const sizePath = "/acme.registry.v1.SizeService/ImageShouldBeAtMost"

func (s *sizes) ImageShouldBeAtMost(ctx context.Context, req Request, image string, limit int) (Response, error) {
	args := s.Called(ctx, req, image, limit)
	resp, _ := args.Get(0).(Response)
	return resp, args.Error(1)
}

func sizeService(t *testing.T) service {
	t.Helper()
	s, err := newService("acme.registry.v1.SizeService", reflect.TypeFor[*sizes]())
	require.NoError(t, err)
	return s
}

func TestOperationWithParameters(t *testing.T) {
	tests := []struct {
		name      string
		arguments []any
		setup     func(*sizes)
		wantErr   string
	}{
		{
			name:      "each value converted to its parameter",
			arguments: []any{"x:1.0", Size(1500)},
			setup: func(s *sizes) {
				s.On("ImageShouldBeAtMost", mock.Anything, mock.Anything, "x:1.0", 1500).Return(Response{}, nil)
			},
		},
		{name: "too few values", arguments: []any{"x:1.0"}, setup: func(*sizes) {}, wantErr: "takes 2 values, got 1"},
		{name: "a value of another type", arguments: []any{"x:1.0", "big"}, setup: func(*sizes) {}, wantErr: "value 1: notation: a string cannot be a int"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := &sizes{}
			tt.setup(s)

			// Act
			_, err := operation(t.Context(), s, "ImageShouldBeAtMost", Request{Method: sizePath, Arguments: tt.arguments})

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			s.AssertExpectations(t)
		})
	}
}

func TestServiceAccepts(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		pattern string
		wantErr string
	}{
		{name: "parameters that take the values", path: sizePath, pattern: "the image {string} should be at most {size}"},
		{name: "another service's operation", path: imagePath, pattern: "anything {name}"},
		{name: "a parameter of another type", path: sizePath, pattern: "the image {string} should be at most {duration}", wantErr: "{duration} cannot be a int"},
		{name: "a bad declaration", path: sizePath, pattern: "the image {name}", wantErr: "unknown placeholder {name}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := sizeService(t).accepts(tt.path, tt.pattern)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			assert.NoError(t, err)
		})
	}
}
