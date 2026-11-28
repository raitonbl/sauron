package usecase

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/integration/plugin"
)

func TestListPluginsUseCase(t *testing.T) {
	npm := plugin.Descriptor{
		Alias: "npm", Name: "npm", Description: "Sentences for npm packages", Version: "0.3.1",
		Settings: []plugin.Setting{{Key: "token", Sensitive: true}, {Key: "registry", Value: "https://registry.npmjs.org"}},
	}
	leaky := npm
	leaky.Settings = []plugin.Setting{{Key: "token", Value: "s3cr3t", Sensitive: true}, {Key: "registry", Value: "https://registry.npmjs.org"}}
	zeta := plugin.Descriptor{Alias: "zeta"}
	npmJSON := `{"id":"npm","name":"npm","description":"Sentences for npm packages","version":"0.3.1",` +
		`"setting":[{"key":"registry","value":"https://registry.npmjs.org"},{"key":"token","sensitive":true}]}`
	tests := []struct {
		name        string
		descriptors []plugin.Descriptor
		want        string
	}{
		{"sorted by alias", []plugin.Descriptor{zeta, npm}, `[` + npmJSON + `,{"id":"zeta"}]`},
		{"a sensitive value carried by mistake", []plugin.Descriptor{leaky}, `[` + npmJSON + `]`},
		{"no plugins", nil, `[]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			uc := NewListPluginsUseCase(func() []plugin.Descriptor { return tt.descriptors })

			// Act
			got, err := uc.Execute(t.Context(), ListPluginsRequest{})

			// Assert
			require.NoError(t, err)
			body, err := json.Marshal(got.Items)
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(body))
			assert.Equal(t, len(tt.descriptors), got.Total)
		})
	}
}
