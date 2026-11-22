package extension

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewGRPCPlugin(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		wantErr bool
	}{
		{name: "a service of operations", opts: []Option{WithService("acme.registry.v1.RegistryService", (*registry)(nil))}},
		{name: "no service", wantErr: true},
		{name: "a wrong service", opts: []Option{WithService("acme.registry.v1.RegistryService", (*MockBasedExtension)(nil))}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			factory := &MockBasedFactory{}

			// Act
			p, err := NewGRPCPlugin(factory, tt.opts...)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, p)
				return
			}
			require.NoError(t, err)
			assert.Len(t, p.services, 1)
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
			p := &GRPCPlugin{}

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
			p := &GRPCPlugin{}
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
