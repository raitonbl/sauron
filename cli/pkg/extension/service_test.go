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
