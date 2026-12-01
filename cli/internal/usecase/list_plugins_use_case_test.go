package usecase

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

func TestListPluginsUseCase(t *testing.T) {
	npm := service.Plugin{
		Alias: "npm", Name: "npm", Description: "Sentences for npm packages", Version: "0.3.1", Kind: "package",
		Settings: []service.PluginSetting{{Key: "token", Sensitive: true}, {Key: "registry", Value: "https://registry.npmjs.org"}},
	}
	leaky := npm
	leaky.Settings = []service.PluginSetting{{Key: "token", Value: "s3cr3t", Sensitive: true}, {Key: "registry", Value: "https://registry.npmjs.org"}}
	zeta := service.Plugin{Alias: "zeta"}
	npmJSON := `{"id":"npm","name":"npm","description":"Sentences for npm packages","version":"0.3.1","kind":"package",` +
		`"setting":[{"key":"registry","value":"https://registry.npmjs.org"},{"key":"token","sensitive":true}]}`
	tests := []struct {
		name    string
		plugins []service.Plugin
		want    string
	}{
		{"sorted by alias", []service.Plugin{zeta, npm}, `[` + npmJSON + `,{"id":"zeta"}]`},
		{"a sensitive value carried by mistake", []service.Plugin{leaky}, `[` + npmJSON + `]`},
		{"no plugins", nil, `[]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			plugins := &servicemock.MockBasedPluginService{}
			plugins.On("List").Return(tt.plugins).Once()
			uc := newListPluginsUseCase(plugins)

			// Act
			got, err := uc.Execute(t.Context(), ListPluginsRequest{})

			// Assert
			require.NoError(t, err)
			plugins.AssertExpectations(t)
			body, err := json.Marshal(got.Items)
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(body))
			assert.Equal(t, len(tt.plugins), got.Total)
		})
	}
}
