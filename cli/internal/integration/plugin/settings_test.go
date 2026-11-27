package plugin

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/delfimarime/sauron/plugin-sdk/extension"
)

// sensitiveAuthSchema is a required object whose one member comes only from its variable.
var sensitiveAuthSchema = extension.Schema{"auth": {Type: extension.TypeObject, Required: true, Attributes: extension.Schema{
	"token": {Type: extension.TypeString, Required: true, Sensitive: true},
}}}

func TestPluginSettingsResolve(t *testing.T) {
	tests := []struct {
		name        string
		schema      extension.Schema
		configured  map[string]any
		environment map[string]string
		refused     []string
		credentials bool
		want        map[string]any
		wantSecrets []string
		wantMsg     []string
	}{
		{
			name:       "values of their declared types",
			schema:     vaultSchema,
			configured: map[string]any{"name": "vault", "retries": 3, "verbose": true, "hosts": []any{"a", "b"}},
			want:       map[string]any{"name": "vault", "retries": float64(3), "verbose": true, "hosts": []any{"a", "b"}},
		},
		{
			name:       "every Go number is a number",
			schema:     extension.Schema{"a": {Type: extension.TypeNumber}, "b": {Type: extension.TypeNumber}, "c": {Type: extension.TypeNumber}, "d": {Type: extension.TypeNumber}},
			configured: map[string]any{"a": int64(-2), "b": uint8(7), "c": float32(0.5), "d": 1.25},
			want:       map[string]any{"a": float64(-2), "b": float64(7), "c": float64(0.5), "d": 1.25},
		},
		{
			name:       "text parsed to the declared type, from --set or the file alike",
			schema:     vaultSchema,
			configured: map[string]any{"retries": "3", "verbose": "false", "name": "3"},
			want:       map[string]any{"retries": float64(3), "verbose": false, "name": "3"},
		},
		{name: "no settings and an empty schema", want: map[string]any{}},
		{
			name:       "an absent optional attribute stays absent",
			schema:     vaultSchema,
			configured: map[string]any{},
			want:       map[string]any{},
		},
		{
			name:        "a key the schema does not declare, at any depth",
			schema:      vaultSchema,
			configured:  map[string]any{"tokn": "s3cret-value", "auth": map[string]any{"url": "https://vault.local", "tokn": "s3cret-value"}},
			credentials: false,
			want:        map[string]any{"auth": map[string]any{"url": "https://vault.local"}},
			wantMsg:     []string{"auth.tokn: unknown attribute", "tokn: unknown attribute"},
		},
		{
			name:   "a value of another type, or text that does not parse, never quoted",
			schema: vaultSchema,
			configured: map[string]any{
				"name": 7, "retries": "s3cret-value", "verbose": "s3cret-value", "hosts": "a,b",
				"auth": "s3cret-value",
			},
			want: map[string]any{},
			wantMsg: []string{
				"auth: expected an object, got a string", "hosts: expected a list of strings, got a string",
				"name: expected a string, got a number", "retries: expected a number, got a string",
				"verbose: expected a bool, got a string",
			},
		},
		{
			name:       "a bool is no number, a number no bool, a key with no value nothing",
			schema:     vaultSchema,
			configured: map[string]any{"retries": true, "verbose": 1, "name": nil},
			want:       map[string]any{},
			wantMsg:    []string{"name: expected a string, got no value", "retries: expected a number, got a bool", "verbose: expected a bool, got a number"},
		},
		{
			name:       "a list holding another type than strings",
			schema:     vaultSchema,
			configured: map[string]any{"hosts": []any{"a", 2, map[string]any{}}},
			want:       map[string]any{},
			wantMsg:    []string{"hosts[1]: expected a string, got a number", "hosts[2]: expected a string, got an object"},
		},
		{
			name:        "a sensitive attribute in the configuration is refused and still masked",
			schema:      vaultSchema,
			configured:  map[string]any{"auth": map[string]any{"url": "https://vault.local", "token": "s3cret-token", "pin": 123456}},
			credentials: true,
			want:        map[string]any{"auth": map[string]any{"url": "https://vault.local"}},
			wantSecrets: []string{"123456", "s3cret-token"},
			wantMsg:     []string{"auth.pin: is sensitive: set SAURON_PLUGIN_VAULT_AUTH_PIN", "auth.token: is sensitive: set SAURON_PLUGIN_VAULT_AUTH_TOKEN"},
		},
		{
			name:        "environment values parsed and laid over the configuration, a missing object created",
			schema:      vaultSchema,
			configured:  map[string]any{"retries": 1, "name": "vault"},
			environment: map[string]string{"retries": "5", "verbose": "true", "auth.url": "https://vault.local", "auth.token": "s3cret-token", "auth.pin": "424242"},
			credentials: true,
			want: map[string]any{
				"name": "vault", "retries": float64(5), "verbose": true,
				"auth": map[string]any{"url": "https://vault.local", "token": "s3cret-token", "pin": float64(424242)},
			},
			wantSecrets: []string{"424242", "s3cret-token"},
		},
		{
			name:        "an environment value laid into an object of the configuration",
			schema:      vaultSchema,
			configured:  map[string]any{"auth": map[string]any{"url": "https://vault.local"}},
			environment: map[string]string{"auth.token": "s3cret-token"},
			credentials: true,
			want:        map[string]any{"auth": map[string]any{"url": "https://vault.local", "token": "s3cret-token"}},
			wantSecrets: []string{"s3cret-token"},
		},
		{
			name:        "an environment value that does not parse, a sensitive one still masked",
			schema:      vaultSchema,
			environment: map[string]string{"retries": "many", "verbose": "maybe", "auth.pin": "s3cret-pin"},
			want:        map[string]any{},
			wantSecrets: []string{"s3cret-pin"},
			wantMsg: []string{
				"SAURON_PLUGIN_VAULT_AUTH_PIN: not a number", "SAURON_PLUGIN_VAULT_RETRIES: not a number", "SAURON_PLUGIN_VAULT_VERBOSE: not a bool",
			},
		},
		{
			name:        "a list from the environment",
			schema:      vaultSchema,
			environment: map[string]string{"hosts": "a,b"},
			want:        map[string]any{},
			wantMsg:     []string{"SAURON_PLUGIN_VAULT_HOSTS: hosts is a list: set it in the configuration file"},
		},
		{
			name:        "a required member of a present object, the sensitive one included when configuring",
			schema:      vaultSchema,
			configured:  map[string]any{"auth": map[string]any{}},
			credentials: true,
			want:        map[string]any{"auth": map[string]any{}},
			wantMsg:     []string{"auth.token: is required", "auth.url: is required"},
		},
		{
			name:       "without credentials a required sensitive attribute may be absent",
			schema:     vaultSchema,
			configured: map[string]any{"auth": map[string]any{}},
			want:       map[string]any{"auth": map[string]any{}},
			wantMsg:    []string{"auth.url: is required"},
		},
		{
			name:        "an absent required object is created empty, its members checked",
			schema:      extension.Schema{"auth": {Type: extension.TypeObject, Required: true, Attributes: extension.Schema{"url": {Type: extension.TypeString}}}},
			credentials: true,
			want:        map[string]any{"auth": map[string]any{}},
		},
		{
			name:   "without credentials an absent required object of sensitive members passes",
			schema: sensitiveAuthSchema,
			want:   map[string]any{"auth": map[string]any{}},
		},
		{
			name:        "when configuring an absent required object reports its required sensitive member",
			schema:      sensitiveAuthSchema,
			credentials: true,
			want:        map[string]any{"auth": map[string]any{}},
			wantMsg:     []string{"auth.token: is required"},
		},
		{
			name:        "a required object of another type is reported once",
			schema:      sensitiveAuthSchema,
			configured:  map[string]any{"auth": "x"},
			credentials: true,
			want:        map[string]any{},
			wantMsg:     []string{"auth: expected an object, got a string"},
		},
		{
			name:        "a setting whose variable is refused is not also reported as required",
			schema:      sensitiveAuthSchema,
			refused:     []string{"auth.token"},
			credentials: true,
			want:        map[string]any{"auth": map[string]any{}},
		},
		{
			name:        "a refused value is not also reported as required",
			schema:      vaultSchema,
			configured:  map[string]any{"auth": map[string]any{"url": 7, "token": "s3cret-token"}},
			credentials: true,
			want:        map[string]any{"auth": map[string]any{}},
			wantSecrets: []string{"s3cret-token"},
			wantMsg:     []string{"auth.token: is sensitive: set SAURON_PLUGIN_VAULT_AUTH_TOKEN", "auth.url: expected a string, got a number"},
		},
		{
			name:        "a sensitive value refused in the configuration, then given by the environment",
			schema:      vaultSchema,
			configured:  map[string]any{"auth": map[string]any{"url": "https://vault.local", "token": "s3cret-old"}},
			environment: map[string]string{"auth.token": "s3cret-new"},
			credentials: true,
			want:        map[string]any{"auth": map[string]any{"url": "https://vault.local", "token": "s3cret-new"}},
			wantSecrets: []string{"s3cret-old", "s3cret-new"},
			wantMsg:     []string{"auth.token: is sensitive: set SAURON_PLUGIN_VAULT_AUTH_TOKEN"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := pluginSettings{
				variablePrefix: "SAURON_PLUGIN_VAULT_",
				schema:         tt.schema,
				configured:     tt.configured,
				environment:    tt.environment,
				refused:        tt.refused,
				credentials:    tt.credentials,
			}

			// Act
			got := s.resolve()

			// Assert
			assert.Equal(t, tt.want, got.values)
			assert.ElementsMatch(t, tt.wantSecrets, got.secrets)
			var msgs []string
			for _, d := range got.diagnostics {
				_, isSetting := errors.AsType[*extension.SettingError](d)
				assert.True(t, isSetting, "a SettingError: %v", d)
				assert.NotContains(t, d.Error(), "s3cret")
				msgs = append(msgs, d.Error())
			}
			assert.Equal(t, tt.wantMsg, msgs)
		})
	}
}
