package builtin

import (
	"net/http"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/argo"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/github"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin/gitlab"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

func TestNewFxOptions(t *testing.T) {
	tests := []struct {
		name       string
		repository config.Repository
		engines    map[string]config.Engine
		engine     string
		want       func(t *testing.T, d Driver)
		wantErr    error
	}{
		{name: "GitLab and its CI", repository: config.Repository{Kind: config.KindGitLab, URL: "https://gitlab.local", Token: "t"}, want: func(t *testing.T, d Driver) { assert.IsType(t, &gitlab.CI{}, d) }},
		{name: "GitHub and its CI", repository: config.Repository{Kind: config.KindGitHub, Token: "t"}, want: func(t *testing.T, d Driver) { assert.IsType(t, &github.CI{}, d) }},
		{
			name:       "GitHub and Argo Workflows",
			repository: config.Repository{Kind: config.KindGitHub, Token: "t"},
			engines:    map[string]config.Engine{"argo": argoEngine},
			engine:     "argo",
			want: func(t *testing.T, d Driver) {
				assert.IsType(t, &github.Repository{}, d.(simpleDriverImplementation).cleanableRepository)
				assert.IsType(t, &argo.Engine{}, d.(simpleDriverImplementation).cleanableEngine)
			},
		},
		{name: "no repository", wantErr: ErrNoRepository},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var drivers DriverFactory
			var tools ToolkitFactory
			cfg := config.Configuration{Repository: tt.repository, Engines: tt.engines, EngineName: tt.engine}

			// Act
			app := fx.New(
				fx.NopLogger,
				fx.Supply(cfg, config.BuildInfo{Name: "sauron"}, &http.Client{}, zap.NewNop(), fx.Annotate(afero.NewMemMapFs(), fx.As(new(afero.Fs)))),
				NewFxOptions(),
				fx.Populate(&drivers, &tools),
			)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, app.Err(), tt.wantErr)
				return
			}
			require.NoError(t, app.Err())
			s := openState(t)
			d, err := drivers(s)
			require.NoError(t, err)
			tt.want(t, d)
			assert.IsType(t, &toolkit{}, tools(workspace.New(s, workspace.Options{}), s, s, d))
		})
	}
}
