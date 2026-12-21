package cmd

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

func TestRunSourceCheck(t *testing.T) {
	tests := []struct {
		name    string
		source  runSource
		target  string
		wantMsg string
	}{
				{name: "a git repository with everything", source: runSource{kind: "git", ref: "v1", subPath: "a/b"}, target: "https://example.com/r.git"},
		{name: "an ssh URI", source: runSource{kind: "git"}, target: "git@example.com:o/r.git"},
		{name: "a ref read as an option", source: runSource{kind: "git", ref: "-x"}, target: "u", wantMsg: `--ref "-x": must not start with -`},
		{name: "a sub-path leaving the repository", source: runSource{kind: "git", subPath: "../x"}, target: "u", wantMsg: `--path "../x": a relative path inside the repository`},
		{name: "an absolute sub-path", source: runSource{kind: "git", subPath: "/x"}, target: "u", wantMsg: `--path "/x": a relative path inside the repository`},
		{name: "the repository's root as a sub-path", source: runSource{kind: "git", subPath: "."}, target: "u", wantMsg: `--path ".": a relative path inside the repository`},
		{name: "a backslash in the sub-path", source: runSource{kind: "git", subPath: `a\b`}, target: "u", wantMsg: `--path "a\\b": a relative path inside the repository`},
		{name: "invalid UTF-8 in the sub-path", source: runSource{kind: "git", subPath: "a\xffb"}, target: "u", wantMsg: `--path "a\xffb": a relative path inside the repository`},
		{name: "a ref with whitespace", source: runSource{kind: "git", ref: "a b"}, target: "u", wantMsg: `--ref "a b": holds whitespace or a control character`},
		{name: "a ref past its length", source: runSource{kind: "git", ref: strings.Repeat("r", 256)}, target: "u", wantMsg: "more than 255 characters"},
		{name: "a URI with a control character", source: runSource{kind: "git"}, target: "https://x/\n", wantMsg: `<uri> "https://x/\n": holds whitespace or a control character`},
		{name: "a URI with credentials and whitespace never echoes them", source: runSource{kind: "git"}, target: "https://me:s3cret@example.com/r .git", wantMsg: "<uri>: holds whitespace or a control character; credentials go in git's credential helper, not in the URI"},
		{name: "a URI read as an option", source: runSource{kind: "git"}, target: "-oProxyCommand=x", wantMsg: `<uri> "-oProxyCommand=x": must not start with -`},
		{name: "a URI with credentials never echoes them", source: runSource{kind: "git"}, target: "https://me:s3cret@example.com/r.git", wantMsg: "<uri>: credentials go in git's credential helper, not in the URI"},
		{name: "credentials in a URI that url.Parse rejects", source: runSource{kind: "git"}, target: "HTTPS://me:s3cret@example.com/r.git/%zz/..", wantMsg: "<uri>: credentials go in git's credential helper, not in the URI"},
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
	r := executeWithErrOut(t, c, "--config", w.cfg, "--name", "x", "--git", "https://example.com/r.git", "--ref", "v1", "--path", "a/b")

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
	r := executeWithErrOut(t, c, "--config", w.cfg, "--name", "x", "--ref", "main", "-d", w.project)

	// Assert
	require.ErrorContains(t, r.err, "--ref and --path take --git")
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
