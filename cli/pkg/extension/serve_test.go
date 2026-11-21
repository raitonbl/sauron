package extension

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
			err := p.close()

			// Assert
			require.NoError(t, err)
			ext.AssertExpectations(t)
		})
	}
}
