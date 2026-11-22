package extension

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
