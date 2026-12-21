package usecase

import (
	"encoding/json"
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestGetInfoUseCase(t *testing.T) {
	tests := []struct {
		name string
		cfg  config.Configuration
		want string
	}{
		{
			name: "engine that is the repository's CI",
			cfg: config.Configuration{
				Home:       "/home/s3cr3t/.sauron",
				Repository: config.Repository{Kind: config.KindGitLab, URL: "https://gitlab.example/acme/app"},
				Engines:    map[string]config.Engine{"gitlab-ci": {Ref: config.RefRepository}},
				EngineName: "gitlab-ci",
			},
			want: `{"version":"1.0.0-SNAPSHOT","hash":"ecc06fc","home":"/home/***/.sauron","repository":{"kind":"gitlab"},` +
				`"engine":{"name":"gitlab-ci","kind":"gitlab"},"maximumConcurrency":%d,"startDate":"2026-12-21T10:00:00Z"}`,
		},
		{
			name: "engine of its own kind",
			cfg: config.Configuration{
				Repository: config.Repository{Kind: config.KindGitLab},
				Engines:    map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows}},
				EngineName: "argo",
			},
			want: `{"version":"1.0.0-SNAPSHOT","hash":"ecc06fc","home":"","repository":{"kind":"gitlab"},` +
				`"engine":{"name":"argo","kind":"argo-workflows"},"maximumConcurrency":%d,"startDate":"2026-12-21T10:00:00Z"}`,
		},
		{
			name: "no repository and no engine",
			cfg:  config.Configuration{},
			want: `{"version":"1.0.0-SNAPSHOT","hash":"ecc06fc","home":"","repository":{},"engine":{},"maximumConcurrency":%d,"startDate":"2026-12-21T10:00:00Z"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			build := config.BuildInfo{Name: "sauron", Version: "1.0.0-SNAPSHOT", Hash: "ecc06fc"}
			mask := &config.SecretMask{}
			mask.Add("s3cr3t")
			uc := getInfoUseCaseStarted(build, tt.cfg, mask, time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC))

			// Act
			got, err := uc.Execute(t.Context(), GetInfoRequest{})

			// Assert
			require.NoError(t, err)
			body, err := json.Marshal(got)
			require.NoError(t, err)
			assert.JSONEq(t, fmt.Sprintf(tt.want, runtime.GOMAXPROCS(0)), string(body))
		})
	}
}
