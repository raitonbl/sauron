package builtin

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/integration/builtin/argo"
	"github.com/delfimarime/hecate/cli/internal/integration/builtin/github"
	"github.com/delfimarime/hecate/cli/internal/integration/builtin/gitlab"
	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
	"github.com/delfimarime/hecate/cli/internal/integration/service"
	"github.com/delfimarime/hecate/cli/internal/integration/service/lifecycle"
)

var argoEngine = config.Engine{Kind: config.KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref"}

func TestNewDriverFactory(t *testing.T) {
	onArgo := map[string]config.Engine{"argo": argoEngine}
	tests := []struct {
		name    string
		cfg     config.Configuration
		want    func(t *testing.T, d Driver)
		wantErr string
	}{
		{
			name: "GitLab and its CI",
			cfg:  config.Configuration{Repository: config.Repository{Kind: config.KindGitLab, Token: "t"}},
			want: func(t *testing.T, d Driver) { assert.IsType(t, &gitlab.CI{}, d) },
		},
		{
			name: "GitHub and its CI, named",
			cfg: config.Configuration{
				Repository: config.Repository{Kind: config.KindGitHub, Token: "t"},
				Engines:    map[string]config.Engine{"ci": {Ref: config.RefRepository}},
				EngineName: "ci",
			},
			want: func(t *testing.T, d Driver) { assert.IsType(t, &github.CI{}, d) },
		},
		{
			name: "GitHub and Argo Workflows",
			cfg:  config.Configuration{Repository: config.Repository{Kind: config.KindGitHub, Token: "t"}, Engines: onArgo, EngineName: "argo"},
			want: func(t *testing.T, d Driver) {
				p, ok := d.(simpleDriverImplementation)
				require.True(t, ok, "got %T", d)
				assert.IsType(t, &github.Repository{}, p.cleanableRepository)
				assert.IsType(t, &argo.Engine{}, p.cleanableEngine)
				assert.NotImplements(t, (*service.GitEngine)(nil), d, "Argo is not the repository's CI")
			},
		},
		{name: "no repository", wantErr: ErrNoRepository.Error()},
		{
			name:    "an unknown repository kind",
			cfg:     config.Configuration{Repository: config.Repository{Kind: "bitbucket", Token: "t"}},
			wantErr: `builtin: repository: unknown kind "bitbucket"`,
		},
		{
			name:    "a GitLab url that does not parse",
			cfg:     config.Configuration{Repository: config.Repository{Kind: config.KindGitLab, URL: "://gitlab", Token: "t"}},
			wantErr: "builtin: gitlab client",
		},
		{
			name:    "a GitHub url that does not parse",
			cfg:     config.Configuration{Repository: config.Repository{Kind: config.KindGitHub, URL: "://github", Token: "t"}},
			wantErr: "builtin: github",
		},
		{
			name: "an unknown engine kind",
			cfg: config.Configuration{
				Repository: config.Repository{Kind: config.KindGitLab, Token: "t"},
				Engines:    map[string]config.Engine{"x": {Kind: "jenkins"}},
				EngineName: "x",
			},
			wantErr: `builtin: engine "x": unknown kind "jenkins"`,
		},
		{
			name: "an Argo url that does not parse",
			cfg: config.Configuration{
				Repository: config.Repository{Kind: config.KindGitLab, Token: "t"},
				Engines:    map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows, URL: "://argo"}},
				EngineName: "argo",
			},
			wantErr: `builtin: engine "argo": argo: url "://argo"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			factory, err := newDriverFactory(tt.cfg, &http.Client{})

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

func TestSimpleDriverImplementationCleanup(t *testing.T) {
	errEngine := errors.New("argo: stop workflow")
	errRepository := errors.New("github: delete branch")
	tests := []struct {
		name       string
		opts       lifecycle.UndoOptions
		engineErr  error
		repoErr    error
		wantErrs   []error
		wantCalled []string
	}{
		{name: "the engine's runs go before the repository's branches", wantCalled: []string{"engine", "repository"}},
		{name: "the options reach both", opts: lifecycle.UndoOptions{MergeRequests: true}, wantCalled: []string{"engine", "repository"}},
		{
			name:       "a failed engine cleanup does not stop the repository's",
			engineErr:  errEngine,
			wantErrs:   []error{errEngine},
			wantCalled: []string{"engine", "repository"},
		},
		{
			name:       "both errors are kept",
			engineErr:  errEngine,
			repoErr:    errRepository,
			wantErrs:   []error{errEngine, errRepository},
			wantCalled: []string{"engine", "repository"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var called []string
			e, r := &MockBasedCleanableEngine{}, &MockBasedCleanableRepository{}
			e.Test(t)
			r.Test(t)
			ctx := t.Context()
			e.On("Cleanup", ctx, tt.opts).Run(func(mock.Arguments) { called = append(called, "engine") }).Return(tt.engineErr).Once()
			r.On("Cleanup", ctx, tt.opts).Run(func(mock.Arguments) { called = append(called, "repository") }).Return(tt.repoErr).Once()
			d := simpleDriverImplementation{cleanableEngine: e, cleanableRepository: r}

			// Act
			err := d.Cleanup(ctx, tt.opts)

			// Assert
			assert.Equal(t, tt.wantCalled, called)
			if tt.wantErrs == nil {
				require.NoError(t, err)
			}
			for _, want := range tt.wantErrs {
				assert.ErrorIs(t, err, want)
			}
			e.AssertExpectations(t)
			r.AssertExpectations(t)
		})
	}
}

// openState returns a scenario's State, open as while a step runs.
func openState(t *testing.T) *runtime.State {
	t.Helper()
	s := runtime.NewState()
	require.NoError(t, s.Open())
	return s
}
