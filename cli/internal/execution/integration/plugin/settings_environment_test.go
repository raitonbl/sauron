package plugin

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/raitonbl/sauron/plugin-sdk/extension"
)

func TestVariablePrefix(t *testing.T) {
	tests := []struct {
		name  string
		alias string
		want  string
	}{
		{name: "a plain name", alias: "vault", want: "SAURON_PLUGIN_VAULT_"},
		{name: "a dash and an underscore both read _", alias: "my-vault_2", want: "SAURON_PLUGIN_MY_VAULT_2_"},
		{name: "a character outside A-Z and 0-9 reads _", alias: "vaulté", want: "SAURON_PLUGIN_VAULT__"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := (&grpcRegistry{}).variablePrefix("SAURON", tt.alias)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestIndexEnvironment(t *testing.T) {
	vault := extension.Schema{
		"retries": {Type: extension.TypeNumber},
		"hosts":   {Type: extension.TypeStringList},
		"auth": {Type: extension.TypeObject, Attributes: extension.Schema{
			"token": {Type: extension.TypeString, Sensitive: true},
			"url":   {Type: extension.TypeString},
		}},
	}
	tests := []struct {
		name    string
		schemas map[string]extension.Schema
		environ map[string]string
		want    map[string]pluginVariables
		wantMsg string
	}{
		{
			name:    "each variable to the leaf it names, an object's members and a list included",
			schemas: map[string]extension.Schema{"vault": vault, "my-deployer": {"url": {Type: extension.TypeString}}},
			environ: map[string]string{
				"SAURON_PLUGIN_VAULT_AUTH_TOKEN": "s3cret-token", "SAURON_PLUGIN_VAULT_HOSTS": "a,b", "SAURON_PLUGIN_MY_DEPLOYER_URL": "https://deploy.local",
			},
			want: map[string]pluginVariables{
				"vault":       {textByPath: map[string]string{"auth.token": "s3cret-token", "hosts": "a,b"}},
				"my-deployer": {textByPath: map[string]string{"url": "https://deploy.local"}},
			},
		},
		{name: "no variable set", schemas: map[string]extension.Schema{"vault": vault}, want: map[string]pluginVariables{}},
		{
			name:    "an object names no variable",
			schemas: map[string]extension.Schema{"vault": vault},
			environ: map[string]string{"SAURON_PLUGIN_VAULT_AUTH": "x"},
			wantMsg: "SAURON_PLUGIN_VAULT_AUTH: names no setting of a configured plugin",
		},
		{
			name:    "a variable of no configured plugin, its value never named",
			schemas: map[string]extension.Schema{"vault": vault},
			environ: map[string]string{"SAURON_PLUGIN_GONE_TOKEN": "s3cret-token", "SAURON_PLUGIN_VAULT_TOKN": "s3cret-token"},
			wantMsg: "SAURON_PLUGIN_GONE_TOKEN: names no setting of a configured plugin\nSAURON_PLUGIN_VAULT_TOKN: names no setting of a configured plugin",
		},
		{
			name:    "a variable with no plugin at all",
			environ: map[string]string{"SAURON_PLUGIN_VAULT_TOKEN": "s3cret-token"},
			wantMsg: "SAURON_PLUGIN_VAULT_TOKEN: names no setting of a configured plugin",
		},
		{
			name: "two plugins' leaves share a variable, set or not",
			schemas: map[string]extension.Schema{
				"vault":      vault,
				"vault_auth": {"token": {Type: extension.TypeString}},
			},
			want:    map[string]pluginVariables{},
			wantMsg: `SAURON_PLUGIN_VAULT_AUTH_TOKEN names plugin "vault" attribute auth.token and plugin "vault_auth" attribute token`,
		},
		{
			name: "two plugins' leaves share a set variable, refused for both",
			schemas: map[string]extension.Schema{
				"vault":      vault,
				"vault_auth": {"token": {Type: extension.TypeString}},
			},
			environ: map[string]string{"SAURON_PLUGIN_VAULT_AUTH_TOKEN": "s3cret-token", "SAURON_PLUGIN_VAULT_RETRIES": "3"},
			want: map[string]pluginVariables{
				"vault":      {textByPath: map[string]string{"retries": "3"}, refusedPaths: []string{"auth.token"}},
				"vault_auth": {refusedPaths: []string{"token"}},
			},
			wantMsg: `SAURON_PLUGIN_VAULT_AUTH_TOKEN names plugin "vault" attribute auth.token and plugin "vault_auth" attribute token`,
		},
		{
			name: "three leaves of one plugin share a variable, the set one is not used",
			schemas: map[string]extension.Schema{"vault": {
				"a_b_c": {Type: extension.TypeString},
				"a":     {Type: extension.TypeObject, Attributes: extension.Schema{"b_c": {Type: extension.TypeString}}},
				"a_b":   {Type: extension.TypeObject, Attributes: extension.Schema{"c": {Type: extension.TypeStringList}}},
			}},
			environ: map[string]string{"SAURON_PLUGIN_VAULT_A_B_C": "s3cret-token"},
			want:    map[string]pluginVariables{"vault": {refusedPaths: []string{"a.b_c", "a_b.c", "a_b_c"}}},
			wantMsg: `SAURON_PLUGIN_VAULT_A_B_C names plugin "vault" attribute a.b_c, plugin "vault" attribute a_b.c and plugin "vault" attribute a_b_c`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := (&grpcRegistry{}).indexEnvironment("SAURON", tt.schemas, tt.environ)

			// Assert
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				assert.NotContains(t, err.Error(), "s3cret")
			} else {
				assert.NoError(t, err)
			}
			if tt.want != nil {
				assert.Equal(t, tt.want, got)
			}
		})
	}
}
