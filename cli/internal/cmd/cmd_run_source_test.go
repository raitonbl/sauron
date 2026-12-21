package cmd

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	usecasemock "github.com/raitonbl/sauron/cli/internal/app/usecase/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

func TestRunSourceCheck(t *testing.T) {
	tests := []struct {
		name    string
		source  runSource
		target  string
		wantMsg string
	}{
		{name: "a local folder", source: runSource{kind: "local"}, target: "smoke"},
		{name: "a git repository with everything", source: runSource{kind: "git", ref: "v1", subPath: "a/b"}, target: "https://example.com/r.git"},
		{name: "an ssh URI", source: runSource{kind: "git"}, target: "git@example.com:o/r.git"},
		{name: "another type", source: runSource{kind: "svn"}, target: "x", wantMsg: `--type "svn": local or git`},
		{name: "a ref without git", source: runSource{kind: "local", ref: "main"}, target: "x", wantMsg: "--ref takes --type git"},
		{name: "a sub-path without git", source: runSource{kind: "local", subPath: "a"}, target: "x", wantMsg: "--sub-path takes --type git"},
		{name: "a ref read as an option", source: runSource{kind: "git", ref: "-x"}, target: "u", wantMsg: `--ref "-x": must not start with -`},
		{name: "a sub-path leaving the repository", source: runSource{kind: "git", subPath: "../x"}, target: "u", wantMsg: `--sub-path "../x": a relative path inside the repository`},
		{name: "an absolute sub-path", source: runSource{kind: "git", subPath: "/x"}, target: "u", wantMsg: `--sub-path "/x": a relative path inside the repository`},
		{name: "the repository's root as a sub-path", source: runSource{kind: "git", subPath: "."}, target: "u", wantMsg: `--sub-path ".": a relative path inside the repository`},
		{name: "a backslash in the sub-path", source: runSource{kind: "git", subPath: `a\b`}, target: "u", wantMsg: `--sub-path "a\\b": a relative path inside the repository`},
		{name: "invalid UTF-8 in the sub-path", source: runSource{kind: "git", subPath: "a\xffb"}, target: "u", wantMsg: `--sub-path "a\xffb": a relative path inside the repository`},
		{name: "a ref with whitespace", source: runSource{kind: "git", ref: "a b"}, target: "u", wantMsg: `--ref "a b": holds whitespace or a control character`},
		{name: "a ref past its length", source: runSource{kind: "git", ref: strings.Repeat("r", 256)}, target: "u", wantMsg: "more than 255 characters"},
		{name: "a URI with a control character", source: runSource{kind: "git"}, target: "https://x/\n", wantMsg: `<uri> "https://x/\n": holds whitespace or a control character`},
		{name: "a URI with credentials and whitespace never echoes them", source: runSource{kind: "git"}, target: "https://me:s3cret@example.com/r .git", wantMsg: "<uri>: holds whitespace or a control character; credentials go in git's credential helper, not in the URI"},
		{name: "a URI read as an option", source: runSource{kind: "git"}, target: "-oProxyCommand=x", wantMsg: `<uri> "-oProxyCommand=x": must not start with -`},
		{name: "a URI with credentials never echoes them", source: runSource{kind: "git"}, target: "https://me:s3cret@example.com/r.git", wantMsg: "<uri>: credentials go in git's credential helper, not in the URI"},
		{name: "credentials in a URI that url.Parse rejects", source: runSource{kind: "git"}, target: "HTTPS://me:s3cret@example.com/r.git/%zz/..", wantMsg: "<uri>: credentials go in git's credential helper, not in the URI"},
		{name: "a whole file", source: runSource{kind: "local", scenarios: []string{"a.feature"}}, target: "smoke"},
		{name: "scenarios of a name", source: runSource{kind: "local", scenarios: []string{"a.feature:Deploy waits", "b.feature:X"}}, target: "smoke"},
		{name: "an entry that is no feature", source: runSource{kind: "local", scenarios: []string{"a.txt"}}, target: "smoke", wantMsg: `--scenario "a.txt"`},
		{name: "an entry naming the feature file given", source: runSource{kind: "local", scenarios: []string{"a.feature:X"}}, target: filepath.Join("d", "a.feature")},
		{
			name:    "an entry naming another file than the feature file given",
			source:  runSource{kind: "local", scenarios: []string{"b.feature"}},
			target:  filepath.Join("d", "a.feature"),
			wantMsg: `--scenario "b.feature": names a file other than ` + filepath.Join("d", "a.feature"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := tt.source.check(tt.target)

			// Assert
			if tt.wantMsg == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tt.wantMsg)
			assert.NotContains(t, err.Error(), "s3cret")
			assert.True(t, (KindOf(err) == KindUsage))
		})
	}
}

func TestRunSourceOpen(t *testing.T) {
	// Arrange
	local, git := &service.ProjectSource{}, &service.ProjectSource{}
	failed := errors.New("boom")
	var gotLocal string
	var gotGit [3]string
	openLocal := func(path string, _ config.Configuration) (*service.ProjectSource, error) {
		gotLocal = path
		return local, nil
	}
	openGit := func(_ context.Context, _ config.Configuration, uri, ref, subPath string) (*service.ProjectSource, error) {
		gotGit = [3]string{uri, ref, subPath}
		return git, failed
	}
	tests := []struct {
		name    string
		source  runSource
		want    *service.ProjectSource
		wantErr error
	}{
		{name: "a local path", source: runSource{kind: "local"}, want: local},
		{name: "a git URI with its ref and sub-path", source: runSource{kind: "git", ref: "v1", subPath: "a"}, want: git, wantErr: failed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := tt.source.open(t.Context(), config.Configuration{}, "target", openLocal, openGit)

			// Assert
			assert.Same(t, tt.want, got)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
	assert.Equal(t, "target", gotLocal)
	assert.Equal(t, [3]string{"target", "v1", "a"}, gotGit)
}

func TestNewRunCmdOpensTheSourceTheFlagsName(t *testing.T) {
	// Arrange
	w := newWorkspace(t)
	var gotURI, gotRef, gotSub string
	c := newRunCmd(build, optionsWith(func(o *options) {
		o.openGit = func(_ context.Context, _ config.Configuration, uri, ref, sub string) (*service.ProjectSource, error) {
			gotURI, gotRef, gotSub = uri, ref, sub
			return nil, errors.New("git: clone failed")
		}
	}))
	c.SilenceUsage = true

	// Act
	r := executeWithErrOut(t, c, "--config", w.cfg, "--type", "git", "--ref", "v1", "--sub-path", "a/b", "https://example.com/r.git")

	// Assert
	require.ErrorContains(t, r.err, "git: clone failed")
	assert.False(t, (KindOf(r.err) == KindUsage), "a git failure comes after the application starts")
	assert.Equal(t, []string{"https://example.com/r.git", "v1", "a/b"}, []string{gotURI, gotRef, gotSub})
}

func TestNewRunCmdRefusesTheSourceFlagsBeforeAnythingOpens(t *testing.T) {
	// Arrange
	w := newWorkspace(t)
	opened := false
	c := newRunCmd(build, optionsWith(func(o *options) {
		o.openLocal = func(string, config.Configuration) (*service.ProjectSource, error) {
			opened = true
			return nil, errors.New("opened")
		}
	}))
	c.SilenceUsage = true

	// Act
	r := executeWithErrOut(t, c, "--config", w.cfg, "--ref", "main", w.project)

	// Assert
	require.ErrorContains(t, r.err, "--ref takes --type git")
	assert.True(t, (KindOf(r.err) == KindUsage))
	assert.False(t, opened)
}

func TestRunSourceSelection(t *testing.T) {
	tests := []struct {
		name   string
		source runSource
		target string
		want   []string
	}{
		{name: "a folder selects everything", source: runSource{kind: "local"}, target: "smoke"},
		{name: "a feature file selects only itself", source: runSource{kind: "local"}, target: filepath.Join("d", "a.feature"), want: []string{"a.feature"}},
		{name: "the entries given win", source: runSource{kind: "local", scenarios: []string{"a.feature:X"}}, target: filepath.Join("d", "a.feature"), want: []string{"a.feature:X"}},
		{name: "a git URI is no file", source: runSource{kind: "git"}, target: "https://h/r.feature"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.source.selection(tt.target)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRunWithHandsTheSourceAndTheSelectionToBothUseCases(t *testing.T) {
	// Arrange
	src := &service.ProjectSource{}
	scenario := []string{"a.feature:Deploy waits"}
	validate := &usecasemock.MockBasedUseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]{}
	validate.On("Execute", mock.Anything, executionusecase.ValidateRequest{Source: src, Scenario: scenario}).
		Return(&executionusecase.ValidateResult{State: "INVALID"}, nil).Once()
	run := &usecasemock.MockBasedUseCase[executionusecase.RunRequest, executionusecase.RunResult]{}
	cfg := config.Configuration{EnvPrefix: "SAURON"}
	deps := runDeps{Validate: validate, Run: run, Mask: config.NewSecretMask(cfg), Cfg: cfg}

	// Act
	err := runWith(t.Context(), io.Discard, io.Discard, deps, executionusecase.RunRequest{Path: "p", Source: src, Scenario: scenario}, time.Minute)

	// Assert
	assert.ErrorIs(t, err, errInvalidFeatures)
	validate.AssertExpectations(t)
	run.AssertNotCalled(t, "Execute", mock.Anything, mock.Anything)
}
