package builtin

import (
	"net/http"
	"testing"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/integration/builtin/argo"
	"github.com/delfimarime/hecate/cli/internal/integration/builtin/github"
	"github.com/delfimarime/hecate/cli/internal/integration/builtin/gitlab"
	"github.com/delfimarime/hecate/cli/internal/integration/state"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
)

var argoEngine = config.Engine{Kind: config.KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref"}

func TestNewDriverFactory(t *testing.T) {
	glc, err := gl.NewClient("t")
	require.NoError(t, err)
	ghc, err := gh.NewClient()
	require.NoError(t, err)
	onArgo := map[string]config.Engine{"argo": argoEngine}
	tests := []struct {
		name    string
		cfg     config.Configuration
		gitlab  *gl.Client
		github  *gh.Client
		argo    argo.Client
		want    func(t *testing.T, d Driver)
		wantErr string
	}{
		{
			name:   "GitLab and its CI",
			cfg:    config.Configuration{Repository: config.Repository{Kind: config.KindGitLab}},
			gitlab: glc,
			want:   func(t *testing.T, d Driver) { assert.IsType(t, &gitlab.CI{}, d) },
		},
		{
			name: "GitHub and its CI, named",
			cfg: config.Configuration{
				Repository: config.Repository{Kind: config.KindGitHub},
				Engines:    map[string]config.Engine{"ci": {Ref: config.RefRepository}},
				EngineName: "ci",
			},
			github: ghc,
			want:   func(t *testing.T, d Driver) { assert.IsType(t, &github.CI{}, d) },
		},
		{
			name:   "GitHub and Argo Workflows",
			cfg:    config.Configuration{Repository: config.Repository{Kind: config.KindGitHub}, Engines: onArgo, EngineName: "argo"},
			github: ghc,
			argo:   &argo.MockBasedClient{},
			want: func(t *testing.T, d Driver) {
				p, ok := d.(simpleDriverImplementation)
				require.True(t, ok, "got %T", d)
				assert.IsType(t, &github.Repository{}, p.Repository)
				assert.IsType(t, &argo.Engine{}, p.Engine)
				assert.NotImplements(t, (*workflow.GitEngine)(nil), d, "Argo is not the repository's CI")
			},
		},
		{name: "no repository", wantErr: ErrNoRepository.Error()},
		{
			name:    "GitLab without its client",
			cfg:     config.Configuration{Repository: config.Repository{Kind: config.KindGitLab}},
			github:  ghc,
			wantErr: "builtin: the repository is gitlab but there is no gitlab client",
		},
		{
			name: "an unknown kind",
			cfg: config.Configuration{
				Repository: config.Repository{Kind: config.KindGitLab},
				Engines:    map[string]config.Engine{"x": {Kind: "jenkins"}},
				EngineName: "x",
			},
			gitlab:  glc,
			wantErr: `builtin: engine "x": unknown kind "jenkins"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			clients := struct {
				fx.In
				Argo   argo.Client `optional:"true"`
				GitHub *gh.Client  `optional:"true"`
				GitLab *gl.Client  `optional:"true"`
			}{Argo: tt.argo, GitHub: tt.github, GitLab: tt.gitlab}

			// Act
			factory, err := newDriverFactory(tt.cfg, clients)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			d, err := factory(openState(t))
			require.NoError(t, err)
			tt.want(t, d)
		})
	}
}

func TestNewArgoClient(t *testing.T) {
	tests := []struct {
		name       string
		cfg        config.Configuration
		wantClient bool
		wantErr    string
	}{
		{name: "no engine selected, no client"},
		{
			name: "the repository's CI, no client",
			cfg:  config.Configuration{Engines: map[string]config.Engine{"ci": {Ref: config.RefRepository}}, EngineName: "ci"},
		},
		{
			name:       "Argo Workflows",
			cfg:        config.Configuration{Engines: map[string]config.Engine{"argo": argoEngine}, EngineName: "argo"},
			wantClient: true,
		},
		{
			name:    "an Argo url that does not parse",
			cfg:     config.Configuration{Engines: map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows, URL: "://argo"}}, EngineName: "argo"},
			wantErr: `builtin: engine "argo": argo: url "://argo"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			out, err := newArgoClient(&http.Client{}, tt.cfg)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			if tt.wantClient {
				assert.IsType(t, &argo.HTTPClient{}, out.Client)
			} else {
				assert.Nil(t, out.Client)
			}
		})
	}
}

// openState returns a scenario's State, open as while a step runs.
func openState(t *testing.T) *state.State {
	t.Helper()
	s := state.New()
	require.NoError(t, s.Open())
	return s
}
