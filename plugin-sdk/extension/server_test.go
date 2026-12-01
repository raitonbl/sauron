package extension

import (
	"cmp"
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/raitonbl/sauron/plugin-sdk/internal/relay"
	"github.com/raitonbl/sauron/plugin-sdk/protocol/extensionpb"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"
)

const imagePath = "/acme.registry.v1.RegistryService/ImageShouldExist"

var validMetadata = Metadata{Name: "acme-registry", Version: "1.4.0"}

func TestNewGRPCPlugin(t *testing.T) {
	tests := []struct {
		name         string
		opts         []Option
		capabilities []Capability
		schema       Schema
		metadata     Metadata
		wantErr      []string
	}{
		{
			name: "a service of operations",
			opts: []Option{WithService("acme.registry.v1.RegistryService", (*registry)(nil))},
			capabilities: []Capability{{
				Expression: expression.MustParse(`the image "{string}" should exist`), Operation: imagePath,
			}},
		},
		{
			name:   "a schema of settings",
			opts:   []Option{WithService("acme.registry.v1.RegistryService", (*registry)(nil))},
			schema: Schema{"url": {Type: TypeString, Required: true}, "auth": {Type: TypeObject, Attributes: Schema{"token": {Type: TypeString, Sensitive: true}}}},
		},
		{
			name:    "a schema with a sensitive list, refused at start",
			opts:    []Option{WithService("acme.registry.v1.RegistryService", (*registry)(nil))},
			schema:  Schema{"hosts": {Type: TypeStringList, Sensitive: true}},
			wantErr: []string{`schema: attribute "hosts": a list of strings cannot be sensitive`},
		},
		{
			name:    "a schema whose two settings read one variable, refused at start",
			opts:    []Option{WithService("acme.registry.v1.RegistryService", (*registry)(nil))},
			schema:  Schema{"auth_token": {Type: TypeString}, "auth": {Type: TypeObject, Attributes: Schema{"token": {Type: TypeString, Sensitive: true}}}},
			wantErr: []string{`schema: attributes "auth.token" and "auth_token" read one variable, SAURON_PLUGIN_<NAME>_AUTH_TOKEN`},
		},
		{
			name: "a sentence whose operation's parameters take its values",
			opts: []Option{WithService("acme.registry.v1.SizeService", (*sizes)(nil))},
			capabilities: []Capability{{
				Expression: expression.MustParse(`the image "{string}" should be at most {size}`), Operation: sizePath,
			}},
		},
		{
			name:     "a plugin with no description",
			opts:     []Option{WithService("acme.registry.v1.RegistryService", (*registry)(nil))},
			metadata: Metadata{Name: "acme-registry", Version: "1.4.0"},
		},
		{
			name:     "a plugin with no name, refused at start",
			opts:     []Option{WithService("acme.registry.v1.RegistryService", (*registry)(nil))},
			metadata: Metadata{Version: "1.4.0"},
			wantErr:  []string{"extension: metadata: name is required"},
		},
		{
			name:     "a plugin with no version, refused at start",
			opts:     []Option{WithService("acme.registry.v1.RegistryService", (*registry)(nil))},
			metadata: Metadata{Name: "acme-registry"},
			wantErr:  []string{"extension: metadata: version is required"},
		},
		{
			name:     "a plugin with no name or version, refused at start",
			opts:     []Option{WithService("acme.registry.v1.RegistryService", (*registry)(nil))},
			metadata: Metadata{Description: "x"},
			wantErr:  []string{"extension: metadata: name is required", "extension: metadata: version is required"},
		},
		{name: "no service", wantErr: []string{"extension: no service"}},
		{
			name:    "a wrong service",
			opts:    []Option{WithService("acme.registry.v1.RegistryService", (*MockBasedExtension)(nil))},
			wantErr: []string{"has no operation"},
		},
		{
			name: "a sentence its operation's parameters cannot take",
			opts: []Option{WithService("acme.registry.v1.SizeService", (*sizes)(nil))},
			capabilities: []Capability{{
				Expression: expression.MustParse(`the image "{string}" should be at most {bool}`), Operation: sizePath,
			}},
			wantErr: []string{`extension: sentence "the image \"{string}\" should be at most {bool}": operation ` + sizePath + `: `},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			factory := &MockBasedFactory{}
			factory.On("Capabilities").Return(tt.capabilities).Maybe()
			factory.On("Schema").Return(tt.schema).Maybe()
			factory.On("Metadata").Return(cmp.Or(tt.metadata, validMetadata)).Maybe()

			// Act
			p, err := NewGRPCPlugin(factory, tt.opts...)

			// Assert
			if len(tt.wantErr) > 0 {
				for _, fragment := range tt.wantErr {
					assert.ErrorContains(t, err, fragment)
				}
				assert.Nil(t, p)
				return
			}
			require.NoError(t, err)
			got, ok := p.(*grpcPlugin)
			require.True(t, ok, "got %T", p)
			assert.Len(t, got.services, 1)
			assert.Equal(t, tt.capabilities, got.capabilities)
			assert.Equal(t, tt.schema, got.schema)
			assert.Equal(t, cmp.Or(tt.metadata, validMetadata), got.metadata)
		})
	}
}

func TestGRPCPluginGRPCClient(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "a plugin only serves"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			p := &grpcPlugin{}

			// Act
			client, err := p.GRPCClient(t.Context(), nil, nil)

			// Assert
			require.Error(t, err)
			assert.Nil(t, client)
		})
	}
}

func TestGRPCPluginClose(t *testing.T) {
	tests := []struct {
		name    string
		serving bool
		setup   func(*MockBasedExtension)
	}{
		{name: "closes the configured extension", serving: true, setup: func(e *MockBasedExtension) { e.On("Close").Return(nil) }},
		{name: "never served", setup: func(*MockBasedExtension) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ext := &MockBasedExtension{}
			tt.setup(ext)
			p := &grpcPlugin{}
			if tt.serving {
				p.server = &grpcServer{ext: ext}
			}

			// Act
			err := p.close(t.Context())

			// Assert
			require.NoError(t, err)
			ext.AssertExpectations(t)
		})
	}
}

func TestGrpcServerConfigure(t *testing.T) {
	settings, err := structpb.NewStruct(map[string]any{"url": "https://nexus.local"})
	require.NoError(t, err)
	// nowhere is a connection gRPC opens lazily, so it is never dialled.
	nowhere, err := grpc.NewClient("passthrough:///nowhere", grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	tests := []struct {
		name      string
		setup     func(*MockBasedFactory)
		existing  Extension
		brokerID  uint32
		broker    dialer
		want      []*extensionpb.Diagnostic
		wantCode  codes.Code
		wantRelay bool
	}{
		{
			name: "accepted settings",
			setup: func(f *MockBasedFactory) {
				f.On("New", mock.Anything, Configuration{Settings: map[string]any{"url": "https://nexus.local"}}).Return(&registry{}, nil)
			},
			want: []*extensionpb.Diagnostic{},
		},
		{
			name: "one setting rejected",
			setup: func(f *MockBasedFactory) {
				f.On("New", mock.Anything, mock.Anything).Return(nil, &SettingError{Key: "auth.token", Err: errors.New("required")})
			},
			want: []*extensionpb.Diagnostic{{Key: "auth.token", Message: "required"}},
		},
		{
			name: "several faults joined",
			setup: func(f *MockBasedFactory) {
				f.On("New", mock.Anything, mock.Anything).Return(nil, errors.Join(&SettingError{Key: "url", Err: errors.New("not a URL")}, errors.New("unreachable")))
			},
			want: []*extensionpb.Diagnostic{{Key: "url", Message: "not a URL"}, {Message: "unreachable"}},
		},
		{
			name: "an extension without the service's operations, closed",
			setup: func(f *MockBasedFactory) {
				ext := &MockBasedExtension{}
				ext.On("Close").Return(nil)
				f.On("New", mock.Anything, mock.Anything).Return(ext, nil)
			},
			want: []*extensionpb.Diagnostic{{Message: "extension: *extension.MockBasedExtension has no operation ImageShouldExist of service acme.registry.v1.RegistryService"}},
		},
		{
			name: "traces relayed to Sauron's broker",
			setup: func(f *MockBasedFactory) {
				f.On("New", mock.Anything, mock.Anything).Return(&registry{}, nil)
			},
			brokerID:  3,
			broker:    dialing(t, nowhere, nil),
			want:      []*extensionpb.Diagnostic{},
			wantRelay: true,
		},
		{
			name:     "a broker ID without a broker",
			setup:    func(*MockBasedFactory) {},
			brokerID: 3,
			wantCode: codes.Unavailable,
		},
		{
			name:     "a broker that cannot dial",
			setup:    func(*MockBasedFactory) {},
			brokerID: 3,
			broker:   dialing(t, nil, errBoom),
			wantCode: codes.Unavailable,
		},
		{
			name:     "configured twice",
			setup:    func(*MockBasedFactory) {},
			existing: &registry{},
			wantCode: codes.FailedPrecondition,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			factory := &MockBasedFactory{}
			tt.setup(factory)
			previous := otel.GetTracerProvider()
			t.Cleanup(func() { otel.SetTracerProvider(previous) })
			s := &grpcServer{factory: factory, services: []service{registryService(t)}, ext: tt.existing, broker: tt.broker, name: "acme-plugin"}

			// Act
			resp, err := s.Configure(t.Context(), &extensionpb.ConfigureRequest{Settings: settings, TraceBrokerId: tt.brokerID})

			// Assert
			if tt.wantCode != codes.OK {
				assert.Equal(t, tt.wantCode, status.Code(err))
				return
			}
			require.NoError(t, err)
			assert.Len(t, resp.GetDiagnostics(), len(tt.want))
			for i, d := range tt.want {
				assert.Equal(t, d.GetKey(), resp.GetDiagnostics()[i].GetKey())
				assert.Equal(t, d.GetMessage(), resp.GetDiagnostics()[i].GetMessage())
			}
			assert.Equal(t, tt.wantRelay, s.stopTracing != nil)
			factory.AssertExpectations(t)
		})
	}
}

func TestGrpcServerCapabilities(t *testing.T) {
	tests := []struct {
		name         string
		capabilities []Capability
		schema       Schema
		metadata     Metadata
		configured   bool
		want         []*extensionpb.Expression
		wantSchema   map[string]*extensionpb.Attribute
		wantMetadata *extensionpb.Metadata
	}{
		{
			name: "the factory's sentences and schema, before Configure",
			capabilities: []Capability{{
				Expression:  expression.MustParse(`the image "{string}" should exist`),
				Operation:   imagePath,
				Description: "The image exists.",
				Example:     `the image "alpine" should exist`,
			}},
			schema:   Schema{"url": {Type: TypeString, Required: true, Description: "The registry."}},
			metadata: Metadata{Name: "acme-registry", Description: "Checks images.", Version: "1.4.0"},
			want: []*extensionpb.Expression{{
				Pattern:     `the image "{string}" should exist`,
				Operation:   imagePath,
				Description: "The image exists.",
				Example:     `the image "alpine" should exist`,
			}},
			wantSchema:   map[string]*extensionpb.Attribute{"url": {Type: extensionpb.Attribute_TYPE_STRING, Required: true, Description: "The registry."}},
			wantMetadata: &extensionpb.Metadata{Name: "acme-registry", Description: "Checks images.", Version: "1.4.0"},
		},
		{
			name:         "the same sentences once configured",
			capabilities: []Capability{{Expression: expression.MustParse(`the image "{string}" should exist`), Operation: imagePath}},
			metadata:     Metadata{Name: "acme-registry", Description: "Checks images.", Version: "1.4.0"},
			configured:   true,
			want:         []*extensionpb.Expression{{Pattern: `the image "{string}" should exist`, Operation: imagePath}},
			wantMetadata: &extensionpb.Metadata{Name: "acme-registry", Description: "Checks images.", Version: "1.4.0"},
		},
		{
			name:         "no description",
			metadata:     Metadata{Name: "acme-registry", Version: "1.4.0"},
			want:         []*extensionpb.Expression{},
			wantMetadata: &extensionpb.Metadata{Name: "acme-registry", Version: "1.4.0"},
		},
		{name: "no sentence", want: []*extensionpb.Expression{}, wantMetadata: &extensionpb.Metadata{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := &grpcServer{capabilities: tt.capabilities, schema: tt.schema, metadata: tt.metadata}
			if tt.configured {
				s.ext = &registry{}
			}

			// Act
			resp, err := s.Capabilities(t.Context(), &extensionpb.CapabilitiesRequest{})

			// Assert
			require.NoError(t, err)
			require.Len(t, resp.GetExpressions(), len(tt.want))
			for i, want := range tt.want {
				assert.True(t, proto.Equal(want, resp.GetExpressions()[i]), "expression %d: %v", i, resp.GetExpressions()[i])
			}
			gotSchema := &extensionpb.CapabilitiesResponse{Schema: resp.GetSchema()}
			assert.True(t, proto.Equal(&extensionpb.CapabilitiesResponse{Schema: tt.wantSchema}, gotSchema), "schema: %v", resp.GetSchema())
			assert.True(t, proto.Equal(tt.wantMetadata, resp.GetMetadata()), "metadata: %v", resp.GetMetadata())
		})
	}
}

func TestGrpcServerOperate(t *testing.T) {
	tests := []struct {
		name       string
		configured bool
		setup      func(*registry)
		wantErr    string
		wantCode   codes.Code
		want       []*extensionpb.ValueChange
	}{
		{
			name:       "a check that holds, with its arguments and path",
			configured: true,
			setup: func(e *registry) {
				e.On("ImageShouldExist", mock.Anything, Request{Method: imagePath, Arguments: []any{"x:1.0"}, Input: Input{Values: NewValues(map[string]any{}), Files: NewFiles("", nil)}}).
					Return(Response{}, nil)
			},
		},
		{
			name:       "the changes it made to the values, in order",
			configured: true,
			setup: func(e *registry) {
				e.On("ImageShouldExist", mock.Anything, mock.Anything).
					Run(func(args mock.Arguments) {
						req := args.Get(1).(Request) //nolint:forcetypeassert // the operation's request
						_ = req.Values.Set("digest", "sha256:1")
						_ = req.Values.Unset("tag")
					}).
					Return(Response{}, nil)
			},
			want: []*extensionpb.ValueChange{
				{Key: "digest", Value: &extensionpb.Argument{Value: &extensionpb.Argument_Text{Text: "sha256:1"}}, Action: extensionpb.ValueChange_ACTION_SET},
				{Key: "tag", Action: extensionpb.ValueChange_ACTION_UNSET},
			},
		},
		{
			name:       "a check that fails",
			configured: true,
			setup: func(e *registry) {
				e.On("ImageShouldExist", mock.Anything, mock.Anything).Return(Response{Error: errors.New("no such image")}, nil)
			},
			wantErr: "no such image",
		},
		{
			name:       "the operation errs",
			configured: true,
			setup:      func(e *registry) { e.On("ImageShouldExist", mock.Anything, mock.Anything).Return(Response{}, errBoom) },
			wantCode:   codes.Unknown,
		},
		{
			name:       "a response that cannot be encoded",
			configured: true,
			setup: func(e *registry) {
				e.On("ImageShouldExist", mock.Anything, mock.Anything).Return(Response{Changes: []Change{{Key: "ch", Value: make(chan int), Action: ActionSet}}}, nil)
			},
			wantCode: codes.Internal,
		},
		{name: "not configured", setup: func(*registry) {}, wantCode: codes.FailedPrecondition},
	}
	arguments := []*extensionpb.Argument{{Value: &extensionpb.Argument_Text{Text: "x:1.0"}}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ext := &registry{}
			tt.setup(ext)
			s := &grpcServer{}
			if tt.configured {
				s.ext = ext
			}

			// Act
			resp, err := s.operate(t.Context(), imagePath, "ImageShouldExist", &extensionpb.OperationRequest{Arguments: arguments})

			// Assert
			if tt.wantCode != codes.OK {
				assert.Equal(t, tt.wantCode, status.Code(err))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantErr, resp.GetError())
			assert.Len(t, resp.GetChanges(), len(tt.want))
			for i, c := range tt.want {
				assert.True(t, proto.Equal(c, resp.GetChanges()[i]), "change %d: %v", i, resp.GetChanges()[i])
			}
			ext.AssertExpectations(t)
		})
	}
}

func TestGrpcServerHandler(t *testing.T) {
	tests := []struct {
		name        string
		dec         func(any) error
		interceptor grpc.UnaryServerInterceptor
		wantPath    string
		wantErr     bool
	}{
		{name: "calls the operation", dec: func(any) error { return nil }},
		{
			name: "through the interceptor, with the path",
			dec:  func(any) error { return nil },
			interceptor: func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
				return handler(ctx, req)
			},
			wantPath: imagePath,
		},
		{name: "a request that cannot be decoded", dec: func(any) error { return errBoom }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ext := &registry{}
			ext.On("ImageShouldExist", mock.Anything, mock.Anything).Return(Response{}, nil)
			s := &grpcServer{ext: ext}
			var path string
			interceptor := tt.interceptor
			if interceptor != nil {
				interceptor = func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
					path = info.FullMethod
					return tt.interceptor(ctx, req, info, handler)
				}
			}

			// Act
			resp, err := s.handler(imagePath, "ImageShouldExist")(s, t.Context(), tt.dec, interceptor)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.IsType(t, &extensionpb.OperationResponse{}, resp)
			assert.Equal(t, tt.wantPath, path)
		})
	}
}

func TestGrpcServerClose(t *testing.T) {
	tests := []struct {
		name        string
		configured  bool
		setup       func(*MockBasedExtension)
		stopTracing relay.Shutdown
		wantErr     error
	}{
		{name: "closes the extension", configured: true, setup: func(e *MockBasedExtension) { e.On("Close").Return(nil) }},
		{name: "the extension's error", configured: true, setup: func(e *MockBasedExtension) { e.On("Close").Return(errBoom) }, wantErr: errBoom},
		{name: "nothing to close", setup: func(*MockBasedExtension) {}},
		{name: "stops relaying traces", setup: func(*MockBasedExtension) {}, stopTracing: func(context.Context) error { return errBoom }, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ext := &MockBasedExtension{}
			tt.setup(ext)
			s := &grpcServer{stopTracing: tt.stopTracing}
			if tt.configured {
				s.ext = ext
			}

			// Act
			err := s.close(t.Context())

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
			ext.AssertExpectations(t)
		})
	}
}

var errBoom = errors.New("boom")

// dialing is a broker whose Dial of id 3 gives conn and err, checked at the test's end.
func dialing(t *testing.T, conn *grpc.ClientConn, err error) *MockBasedDialer {
	t.Helper()
	d := &MockBasedDialer{}
	d.On("Dial", uint32(3)).Return(conn, err).Once()
	t.Cleanup(func() { d.AssertExpectations(t) })
	return d
}
