package builtin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration/builtin/argo"
	"github.com/raitonbl/sauron/cli/internal/integration/builtin/github"
	"github.com/raitonbl/sauron/cli/internal/integration/builtin/gitlab"
	"github.com/raitonbl/sauron/cli/internal/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/lifecycle"
)

var argoEngine = config.Engine{Kind: config.KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref"}

func TestNewDriverFactory(t *testing.T) {
	onArgo := map[string]config.Engine{"argo": argoEngine}
	tests := []struct {
		name string
		cfg  config.Configuration
		want func(t *testing.T, d Driver)
	}{
		{
			name: "GitLab and its CI",
			cfg:  config.Configuration{Repository: config.Repository{Kind: config.KindGitLab, Token: "t"}},
			want: func(t *testing.T, d Driver) {
				assert.IsType(t, &gitlab.CI{}, d)
				assert.Implements(t, (*service.MergeRequestStarter)(nil), d)
			},
		},
		{
			name: "GitLab and its CI, named",
			cfg: config.Configuration{
				Repository: config.Repository{Kind: config.KindGitLab, Token: "t"},
				Engines:    map[string]config.Engine{"ci": {Ref: config.RefRepository}},
				EngineName: "ci",
			},
			want: func(t *testing.T, d Driver) {
				assert.IsType(t, &gitlab.CI{}, d)
				assert.Implements(t, (*service.MergeRequestStarter)(nil), d)
			},
		},
		{
			name: "GitHub and its CI",
			cfg:  config.Configuration{Repository: config.Repository{Kind: config.KindGitHub, Token: "t"}},
			want: func(t *testing.T, d Driver) {
				assert.IsType(t, &github.CI{}, d)
				assert.NotImplements(t, (*service.MergeRequestStarter)(nil), d, "GitHub starts no run on a pull request")
			},
		},
		{
			name: "GitHub and its CI, named",
			cfg: config.Configuration{
				Repository: config.Repository{Kind: config.KindGitHub, Token: "t"},
				Engines:    map[string]config.Engine{"ci": {Ref: config.RefRepository}},
				EngineName: "ci",
			},
			want: func(t *testing.T, d Driver) {
				assert.IsType(t, &github.CI{}, d)
				assert.NotImplements(t, (*service.MergeRequestStarter)(nil), d, "GitHub starts no run on a pull request")
			},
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
				assert.NotImplements(t, (*service.MergeRequestStarter)(nil), d, "Argo is not the repository's CI")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := tt.cfg

			// Act
			factory, err := newDriverFactory(cfg, &http.Client{})

			// Assert
			require.NoError(t, err)
			tt.want(t, factory(openState(t)))
		})
	}
}

// inProcess serves requests with a handler in the test's goroutine, so it works inside a
// synctest bubble.
type inProcess struct {
	h http.Handler
}

func (p inProcess) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	p.h.ServeHTTP(rec, r)
	return rec.Result(), nil
}

func TestNewDriverFactoryCapsJobLogs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		mux := http.NewServeMux()
		mux.HandleFunc("GET /api/v1/workflows/ci/ci-1", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprint(w, `{"metadata":{"name":"ci-1"},"status":{"phase":"Succeeded","nodes":{"b":{"id":"b","name":"ci-1.build","displayName":"build","type":"Pod","phase":"Succeeded","templateName":"build"}}}}`)
		})
		mux.HandleFunc("GET /api/v1/workflows/ci/ci-1/log", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprint(w, `{"result":{"content":"built ok"}}`+"\n")
		})
		cfg := config.Configuration{
			Repository: config.Repository{Kind: config.KindGitHub, Token: "t"},
			Engines:    map[string]config.Engine{"argo": argoEngine},
			EngineName: "argo",
			Execution:  config.Execution{Logs: config.Logs{MaxSize: 4}},
		}
		factory, err := newDriverFactory(cfg, &http.Client{Transport: inProcess{mux}})
		require.NoError(t, err)
		s := openState(t)
		s.WithDir(t.TempDir())
		d := factory(s)
		engine, ok := d.(simpleDriverImplementation).cleanableEngine.(*argo.Engine)
		require.True(t, ok)
		require.NoError(t, engine.Started("ci-1", "ci", ""))

		// Act
		err = d.JobLogShouldContain(ctx, "build", "ok")

		// Assert
		assert.ErrorContains(t, err, "job build log: more than execution.logs.max_size (4 bytes)")
	})
}

func TestNewDriverFactoryPollsOnTheConfiguredSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		start := time.Now()
		var reads []time.Duration
		mux := http.NewServeMux()
		mux.HandleFunc("GET /api/v1/workflows/ci/ci-1", func(w http.ResponseWriter, _ *http.Request) {
			reads = append(reads, time.Since(start))
			phase := "Running"
			if len(reads) == 4 {
				phase = "Succeeded"
			}
			_, _ = fmt.Fprintf(w, `{"metadata":{"name":"ci-1"},"status":{"phase":%q}}`, phase)
		})
		cfg := config.Configuration{
			Repository: config.Repository{Kind: config.KindGitHub, Token: "t"},
			Engines:    map[string]config.Engine{"argo": argoEngine},
			EngineName: "argo",
			Execution:  config.Execution{Poll: config.Poll{Initial: time.Second, Max: 5 * time.Second}},
		}
		factory, err := newDriverFactory(cfg, &http.Client{Transport: inProcess{mux}})
		require.NoError(t, err)
		s := openState(t)
		s.WithDir(t.TempDir())
		d := factory(s)
		engine, ok := d.(simpleDriverImplementation).cleanableEngine.(*argo.Engine)
		require.True(t, ok)
		require.NoError(t, engine.Started("ci-1", "ci", ""))

		// Act
		err = d.WorkflowStatusShouldBe(ctx, service.StatusSucceeded)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []time.Duration{0, time.Second, 3 * time.Second, 7 * time.Second}, reads)
	})
}

func TestNewDriverFactoryRejections(t *testing.T) {
	tests := []struct {
		name    string
		cfg     config.Configuration
		wantErr error
		wantMsg string
	}{
		{name: "no repository", wantErr: errNoRepository, wantMsg: "builtin: the configuration names no repository"},
		{
			name:    "an unknown repository kind",
			cfg:     config.Configuration{Repository: config.Repository{Kind: "bitbucket", Token: "t"}},
			wantMsg: `builtin: repository: unknown kind "bitbucket"`,
		},
		{
			name:    "a GitLab url that does not parse",
			cfg:     config.Configuration{Repository: config.Repository{Kind: config.KindGitLab, URL: "://gitlab", Token: "t"}},
			wantMsg: "builtin: gitlab client",
		},
		{
			name:    "a GitHub url that does not parse",
			cfg:     config.Configuration{Repository: config.Repository{Kind: config.KindGitHub, URL: "://github", Token: "t"}},
			wantMsg: "builtin: github",
		},
		{
			name: "an unknown engine kind",
			cfg: config.Configuration{
				Repository: config.Repository{Kind: config.KindGitLab, Token: "t"},
				Engines:    map[string]config.Engine{"x": {Kind: "jenkins"}},
				EngineName: "x",
			},
			wantMsg: `builtin: engine "x": unknown kind "jenkins"`,
		},
		{
			name: "an Argo url that does not parse",
			cfg: config.Configuration{
				Repository: config.Repository{Kind: config.KindGitLab, Token: "t"},
				Engines:    map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows, URL: "://argo"}},
				EngineName: "argo",
			},
			wantMsg: `builtin: engine "argo": argo: url "://argo"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := tt.cfg

			// Act
			_, err := newDriverFactory(cfg, &http.Client{})

			// Assert
			require.ErrorContains(t, err, tt.wantMsg)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			}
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
			e, r := newCleanableEngine(t), newCleanableRepository(t)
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
		})
	}
}

func newCleanableEngine(t *testing.T) *MockBasedCleanableEngine {
	e := &MockBasedCleanableEngine{}
	e.Test(t)
	t.Cleanup(func() { e.AssertExpectations(t) })
	return e
}

func newCleanableRepository(t *testing.T) *MockBasedCleanableRepository {
	r := &MockBasedCleanableRepository{}
	r.Test(t)
	t.Cleanup(func() { r.AssertExpectations(t) })
	return r
}

func openState(t *testing.T) *runtime.State {
	t.Helper()
	s := runtime.NewState()
	s.Open()
	return s
}
