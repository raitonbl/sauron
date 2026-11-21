package extension

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/delfimarime/hecate/cli/pkg/extension/extensionpb"
)

func TestGrpcServerConfigure(t *testing.T) {
	settings, err := structpb.NewStruct(map[string]any{"url": "https://nexus.local"})
	require.NoError(t, err)
	tests := []struct {
		name     string
		setup    func(*MockBasedFactory)
		existing Extension
		want     []*extensionpb.Diagnostic
		wantCode codes.Code
	}{
		{
			name: "accepted settings",
			setup: func(f *MockBasedFactory) {
				f.On("New", mock.Anything, Configuration{Settings: map[string]any{"url": "https://nexus.local"}}).Return(&MockBasedExtension{}, nil)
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
			name:     "configured twice",
			setup:    func(*MockBasedFactory) {},
			existing: &MockBasedExtension{},
			wantCode: codes.FailedPrecondition,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			factory := &MockBasedFactory{}
			tt.setup(factory)
			s := &grpcServer{factory: factory, ext: tt.existing}

			// Act
			resp, err := s.Configure(t.Context(), &extensionpb.ConfigureRequest{Settings: settings})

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
			factory.AssertExpectations(t)
		})
	}
}

func TestGrpcServerCapabilities(t *testing.T) {
	tests := []struct {
		name       string
		configured bool
		setup      func(*MockBasedExtension)
		want       []string
		wantCode   codes.Code
	}{
		{
			name:       "the extension's expressions",
			configured: true,
			setup: func(e *MockBasedExtension) {
				e.On("Capabilities", mock.Anything).Return([]Expression{{Pattern: `^the image "([^"]*)" should exist$`, Operation: "image"}}, nil)
			},
			want: []string{"image"},
		},
		{
			name:       "the extension fails",
			configured: true,
			setup:      func(e *MockBasedExtension) { e.On("Capabilities", mock.Anything).Return(nil, errors.New("boom")) },
			wantCode:   codes.Unknown,
		},
		{name: "not configured", setup: func(*MockBasedExtension) {}, wantCode: codes.FailedPrecondition},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ext := &MockBasedExtension{}
			tt.setup(ext)
			s := &grpcServer{}
			if tt.configured {
				s.ext = ext
			}

			// Act
			resp, err := s.Capabilities(t.Context(), &extensionpb.CapabilitiesRequest{})

			// Assert
			if tt.wantCode != codes.OK {
				assert.Equal(t, tt.wantCode, status.Code(err))
				return
			}
			require.NoError(t, err)
			var got []string
			for _, e := range resp.GetExpressions() {
				got = append(got, e.GetOperation())
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestGrpcServerExecute(t *testing.T) {
	tests := []struct {
		name       string
		configured bool
		setup      func(*MockBasedExtension)
		want       *extensionpb.ExecuteResponse
		wantCode   codes.Code
	}{
		{
			name:       "a check that holds",
			configured: true,
			setup: func(e *MockBasedExtension) {
				e.On("Execute", mock.Anything, mock.MatchedBy(func(r Request) bool { return r.Method == "image" && r.Values["tag"] == "1.0" })).
					Return(Response{Input: Input{Values: map[string]any{"digest": "sha256:1"}}}, nil)
			},
			want: &extensionpb.ExecuteResponse{},
		},
		{
			name:       "a check that fails",
			configured: true,
			setup: func(e *MockBasedExtension) {
				e.On("Execute", mock.Anything, mock.Anything).Return(Response{Error: errors.New("no such image")}, nil)
			},
			want: &extensionpb.ExecuteResponse{Error: "no such image"},
		},
		{
			name:       "the extension errs",
			configured: true,
			setup:      func(e *MockBasedExtension) { e.On("Execute", mock.Anything, mock.Anything).Return(Response{}, errors.New("boom")) },
			wantCode:   codes.Unknown,
		},
		{
			name:       "a response that cannot be encoded",
			configured: true,
			setup: func(e *MockBasedExtension) {
				e.On("Execute", mock.Anything, mock.Anything).Return(Response{Input: Input{Values: map[string]any{"ch": make(chan int)}}}, nil)
			},
			wantCode: codes.Internal,
		},
		{name: "not configured", setup: func(*MockBasedExtension) {}, wantCode: codes.FailedPrecondition},
	}
	values, err := structpb.NewStruct(map[string]any{"tag": "1.0"})
	require.NoError(t, err)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ext := &MockBasedExtension{}
			tt.setup(ext)
			s := &grpcServer{}
			if tt.configured {
				s.ext = ext
			}

			// Act
			resp, err := s.Execute(t.Context(), &extensionpb.ExecuteRequest{Method: "image", Input: &extensionpb.Input{Values: values}})

			// Assert
			if tt.wantCode != codes.OK {
				assert.Equal(t, tt.wantCode, status.Code(err))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want.GetError(), resp.GetError())
			ext.AssertExpectations(t)
		})
	}
}

func TestGrpcServerClose(t *testing.T) {
	tests := []struct {
		name       string
		configured bool
		setup      func(*MockBasedExtension)
		wantErr    error
	}{
		{name: "closes the extension", configured: true, setup: func(e *MockBasedExtension) { e.On("Close").Return(nil) }},
		{name: "the extension's error", configured: true, setup: func(e *MockBasedExtension) { e.On("Close").Return(errBoom) }, wantErr: errBoom},
		{name: "nothing to close", setup: func(*MockBasedExtension) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ext := &MockBasedExtension{}
			tt.setup(ext)
			s := &grpcServer{}
			if tt.configured {
				s.ext = ext
			}

			// Act
			err := s.close()

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
			ext.AssertExpectations(t)
		})
	}
}

var errBoom = errors.New("boom")
