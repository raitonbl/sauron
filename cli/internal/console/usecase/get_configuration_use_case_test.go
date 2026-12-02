package usecase

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

func TestNewSettingEntryDropsASensitiveValue(t *testing.T) {
	tests := []struct {
		name  string
		entry appusecase.SettingEntry
		want  string
	}{
		{"sensitive", appusecase.NewSettingEntry("token", "s3cr3t", true), `{"key":"token","sensitive":true}`},
		{"plain", appusecase.NewSettingEntry("registry", "https://registry.npmjs.org", false), `{"key":"registry","value":"https://registry.npmjs.org"}`},
		{"false kept", appusecase.NewSettingEntry("enabled", false, false), `{"key":"enabled","value":false}`},
		{"literal with a sensitive value", appusecase.SettingEntry{Key: "token", Value: "s3cr3t", Sensitive: true}, `{"key":"token","sensitive":true}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			entry := tt.entry

			// Act
			got, err := json.Marshal(entry)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
		})
	}
}

func TestGetConfigurationUseCase(t *testing.T) {
	base := func(token, engineToken string) config.Configuration {
		return config.Configuration{
			Repository: config.Repository{Kind: config.KindGitLab, URL: "https://gitlab.example/acme/app", Token: token},
			Engines: map[string]config.Engine{
				"gitlab-ci": {Ref: config.RefRepository, Token: engineToken},
				"argo":      {Kind: config.KindArgoWorkflows, URL: "https://argo.example", Namespace: "ci", GitRefParameter: "ref"},
			},
			EngineName: "gitlab-ci",
			Execution: config.Execution{
				PostExecutionCleanup: config.Cleanup{Enabled: false},
				Commands:             config.Commands{Environment: []string{"HOME"}, MaxOutput: 1024},
			},
			HTTP: config.HTTP{Servers: map[string]config.Server{"api": {URL: "https://api.example"}}},
			Web:  config.Web{WorkDirectory: "/srv/collections", ExecutionCache: config.ExecutionCache{NumberOfRecords: 10, MaximumDuration: 72 * time.Hour}},
		}
	}
	tests := []struct {
		name          string
		cfg           config.Configuration
		wantSensitive []string
	}{
		{"tokens set", base("s3cr3t", "eng1ne"), []string{"engines.gitlab-ci.token", "repository.token"}},
		{"no token", base("", ""), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			uc := newGetConfigurationUseCase(tt.cfg, config.NewSecretMask(tt.cfg))

			// Act
			all, err := uc.Execute(t.Context(), GetConfigurationRequest{})
			page, pageErr := uc.Execute(t.Context(), GetConfigurationRequest{Offset: 1, Limit: 2})

			// Assert
			require.NoError(t, err)
			require.NoError(t, pageErr)
			keys := make([]string, 0, len(all.Items))
			values := map[string]any{}
			var sensitive []string
			for _, e := range all.Items {
				keys = append(keys, e.Key)
				values[e.Key] = e.Value
				if e.Sensitive {
					sensitive = append(sensitive, e.Key)
					assert.Nil(t, e.Value, e.Key)
				}
				assert.False(t, strings.HasPrefix(e.Key, "engines.argo."), e.Key)
				assert.False(t, strings.HasPrefix(e.Key, "http."), e.Key)
			}
			assert.True(t, slices.IsSorted(keys))
			assert.Equal(t, tt.wantSensitive, sensitive)
			assert.Equal(t, "https://gitlab.example/acme/app", values["repository.url"])
			assert.Equal(t, false, values["execution.post_execution_cleanup.enabled"])
			assert.Equal(t, []string{"HOME"}, values["execution.commands.environment"])
			assert.Equal(t, int64(1024), values["execution.commands.max_output"])
			assert.Equal(t, "/srv/collections", values["web.work_directory"])
			assert.Equal(t, int64(10), values["web.execution_cache.number_of_records"])
			assert.Equal(t, "72h0m0s", values["web.execution_cache.maximum_duration"])
			assert.Equal(t, len(all.Items), all.Total)
			body, err := json.Marshal(all.Items)
			require.NoError(t, err)
			assert.NotContains(t, string(body), "s3cr3t")
			assert.NotContains(t, string(body), "eng1ne")
			assert.Equal(t, all.Items[1:3], page.Items)
			assert.Equal(t, all.Total, page.Total)
		})
	}
}

func TestGetConfigurationUseCaseMasksASecretInAPublicValue(t *testing.T) {
	const token = "glpat-s3cr3t"
	tests := []struct {
		name  string
		cfg   config.Configuration
		added []string
		want  map[string]any
	}{
		{
			name: "repository token in the repository's url",
			cfg: config.Configuration{
				Repository: config.Repository{Kind: config.KindGitLab, URL: "https://oauth2:" + token + "@gitlab.example/acme/app", Token: token},
				Engines:    map[string]config.Engine{"gitlab-ci": {Ref: config.RefRepository}},
				EngineName: "gitlab-ci",
			},
			want: map[string]any{"repository.url": "https://oauth2:***@gitlab.example/acme/app"},
		},
		{
			name: "secret added since in a list",
			cfg: config.Configuration{
				Engines:    map[string]config.Engine{"gitlab-ci": {Ref: config.RefRepository}},
				EngineName: "gitlab-ci",
				Execution:  config.Execution{Commands: config.Commands{Environment: []string{"HOME", token}}},
			},
			added: []string{token},
			want:  map[string]any{"execution.commands.environment": []string{"HOME", "***"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			mask := config.NewSecretMask(tt.cfg)
			mask.Add(tt.added...)
			uc := newGetConfigurationUseCase(tt.cfg, mask)

			// Act
			got, err := uc.Execute(t.Context(), GetConfigurationRequest{})

			// Assert
			require.NoError(t, err)
			values := map[string]any{}
			for _, e := range got.Items {
				values[e.Key] = e.Value
			}
			for key, want := range tt.want {
				assert.Equal(t, want, values[key], key)
			}
			body, err := json.Marshal(got.Items)
			require.NoError(t, err)
			assert.NotContains(t, string(body), token)
		})
	}
}

// The REST adapter's configuration sample is this use case's output for a configuration with both tokens set,
// so it holds the real keys. Run with -update to rewrite it.
func TestGetConfigurationUseCaseMatchesTheRESTSample(t *testing.T) {
	// Arrange
	cfg := config.Configuration{
		Repository: config.Repository{Kind: config.KindGitLab, URL: "https://gitlab.example/acme/app", Token: "s3cr3t"},
		Engines:    map[string]config.Engine{"gitlab-ci": {Ref: config.RefRepository, Token: "eng1ne"}},
		EngineName: "gitlab-ci",
		Execution: config.Execution{
			ScenarioTimeout:      5 * time.Minute,
			PostExecutionCleanup: config.Cleanup{Enabled: true},
			Commands:             config.Commands{Environment: []string{"PATH", "HOME"}, MaxOutput: 65536},
		},
		Registries: config.Registries{
			Maven:     config.Registry{Server: "maven-central", PullWait: 2 * time.Minute, Retry: config.Retry{MaxAttempts: 3, Backoff: time.Second}},
			Npm:       config.NpmRegistry{Registry: config.Registry{Server: "npmjs", PullWait: 2 * time.Minute, Retry: config.Retry{MaxAttempts: 3, Backoff: time.Second}}, Client: "npm"},
			Container: config.ContainerRegistry{Provider: config.ProviderDocker, PullWait: 2 * time.Minute, Retry: config.Retry{MaxAttempts: 3, Backoff: time.Second}},
		},
		Web: config.Web{WorkDirectory: "/home/me/.sauron/collections"},
	}
	uc := newGetConfigurationUseCase(cfg, config.NewSecretMask(cfg))

	// Act
	got, err := uc.Execute(t.Context(), GetConfigurationRequest{})

	// Assert
	require.NoError(t, err)
	body, err := jsonv2.Marshal(got.Items)
	require.NoError(t, err)
	v := jsontext.Value(body)
	require.NoError(t, v.Indent(jsontext.WithIndent("  ")))
	assertMatchesRESTSample(t, "configuration.json", append(v, '\n'))
}

// The sample at testdata/golden/<name> of the REST adapter equals got; with -update, got is written there first.
func assertMatchesRESTSample(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("..", "web", "rest", "testdata", "golden", name)
	if *update {
		require.NoError(t, os.WriteFile(path, got, 0o644))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}
