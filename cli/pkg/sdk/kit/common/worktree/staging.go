package worktree

import (
	"context"
	"fmt"
	"slices"

	"github.com/cucumber/godog"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/ecosystem/golang"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/ecosystem/java"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/ecosystem/manifest"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/ecosystem/npm"
)

// The staging sentences read the files they change from the branch the scenario works
// on, or from its base while that branch is new, so the context must name the branch
// first. A second change to the same file builds on the first, and keeps the file as
// first staged against.

// FileIsStagedWith implements `Given the file {{.path}} is staged with:`: the commit
// creates the file or replaces its whole content. A Stater host is asked whether the
// file exists, and in which version.
func (w *Worktree) FileIsStagedWith(ctx context.Context, path string, content *godog.DocString) (context.Context, error) {
	if content == nil {
		return ctx, fmt.Errorf("%s: file %q: a doc string with its content is required", w.cfg.Prefix, path)
	}
	ref, err := w.stagingRef()
	if err != nil {
		return ctx, err
	}
	c, ok := w.staged(path)
	if !ok {
		if c, err = w.stat(ctx, path, ref); err != nil {
			return ctx, err
		}
	}
	c.Content = content.Content
	w.withChange(c)
	return ctx, nil
}

// stat returns the change that writes path on ref, as a Stater host sees the file.
func (w *Worktree) stat(ctx context.Context, path, ref string) (Change, error) {
	s, ok := w.host.(Stater)
	if !ok {
		return Change{Path: path}, nil
	}
	f, err := s.Stat(ctx, path, ref)
	if err != nil {
		return Change{}, err //nolint:wrapcheck // the host's own error, already prefixed
	}
	return Change{Path: path, Exists: f.Exists, Version: f.Version}, nil
}

// NpmPackageVersionIsStagedAs implements `Given the npm package version is staged as
// {{.version}}`.
func (w *Worktree) NpmPackageVersionIsStagedAs(ctx context.Context, version string) (context.Context, error) {
	return ctx, w.stageVersion(ctx, npm.Version, npm.Version.Path, version)
}

// NpmPackageVersionInIsStagedAs implements `Given the npm package version in
// {{.path}} is staged as {{.version}}`.
func (w *Worktree) NpmPackageVersionInIsStagedAs(ctx context.Context, path, version string) (context.Context, error) {
	return ctx, w.stageVersion(ctx, npm.Version, path, version)
}

// MavenProjectVersionIsStagedAs implements `Given the maven project version is staged
// as {{.version}}`.
func (w *Worktree) MavenProjectVersionIsStagedAs(ctx context.Context, version string) (context.Context, error) {
	return ctx, w.stageVersion(ctx, java.MavenVersion, java.MavenVersion.Path, version)
}

// MavenProjectVersionInIsStagedAs implements `Given the maven project version in
// {{.path}} is staged as {{.version}}`.
func (w *Worktree) MavenProjectVersionInIsStagedAs(ctx context.Context, path, version string) (context.Context, error) {
	return ctx, w.stageVersion(ctx, java.MavenVersion, path, version)
}

// GoVersionIsStagedAs implements `Given the go version is staged as {{.version}}`.
func (w *Worktree) GoVersionIsStagedAs(ctx context.Context, version string) (context.Context, error) {
	return ctx, w.stageVersion(ctx, golang.Version, golang.Version.Path, version)
}

// GoVersionInIsStagedAs implements `Given the go version in {{.path}} is staged as
// {{.version}}`.
func (w *Worktree) GoVersionInIsStagedAs(ctx context.Context, path, version string) (context.Context, error) {
	return ctx, w.stageVersion(ctx, golang.Version, path, version)
}

// GoToolchainIsStagedAs implements `Given the go toolchain is staged as
// {{.version}}`.
func (w *Worktree) GoToolchainIsStagedAs(ctx context.Context, version string) (context.Context, error) {
	return ctx, w.stageVersion(ctx, golang.Toolchain, golang.Toolchain.Path, version)
}

// GoToolchainInIsStagedAs implements `Given the go toolchain in {{.path}} is staged as
// {{.version}}`.
func (w *Worktree) GoToolchainInIsStagedAs(ctx context.Context, path, version string) (context.Context, error) {
	return ctx, w.stageVersion(ctx, golang.Toolchain, path, version)
}

// stageVersion stages the manifest at path with its version set by e. The manifest
// must exist: it is read as staged, or else from the branch.
func (w *Worktree) stageVersion(ctx context.Context, e manifest.Editor, path, version string) error {
	ref, err := w.stagingRef()
	if err != nil {
		return err
	}
	c, ok := w.staged(path)
	if !ok {
		f, err := w.host.Read(ctx, path, ref)
		if err != nil {
			return fmt.Errorf("%s: %s: %w", w.cfg.Prefix, e.Name, err)
		}
		c = Change{Path: path, Content: f.Content, Exists: true, Version: f.Version}
	}
	edited, err := e.Edit([]byte(c.Content), version)
	if err != nil {
		return fmt.Errorf("%s: %s in %q: %w", w.cfg.Prefix, e.Name, path, err)
	}
	c.Content = string(edited)
	w.withChange(c)
	return nil
}

// stagingRef is the ref staged files are read from.
func (w *Worktree) stagingRef() (string, error) {
	if err := w.host.Require(); err != nil {
		return "", err //nolint:wrapcheck // the host's own error, already prefixed
	}
	b, err := w.workingBranch()
	if err != nil {
		return "", err
	}
	return b.readRef(), nil
}

// withChange adds a file to the next commit, in place of an earlier change to it.
func (w *Worktree) withChange(c Change) {
	i := slices.IndexFunc(w.changes, func(o Change) bool { return o.Path == c.Path })
	if i < 0 {
		w.changes = append(w.changes, c)
		return
	}
	w.changes[i] = c
}

// staged returns the change staged for path, and whether there is one.
func (w *Worktree) staged(path string) (Change, bool) {
	i := slices.IndexFunc(w.changes, func(c Change) bool { return c.Path == path })
	if i < 0 {
		return Change{}, false
	}
	return w.changes[i], true
}
