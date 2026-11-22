package worktree

import (
	"context"
	"fmt"
	"slices"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/worktree/manifest"
	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// The staging sentences read the files they change from the branch the scenario works
// on, or from its base while that branch is new, so the context must name the branch
// first. A second change to the same file builds on the first, and keeps the file as
// first staged against.

// FileIsStagedWith implements `Given the file {{.path}} is staged with:`: the commit
// creates the file or replaces its whole content. A Stater host is asked whether the
// file exists, and in which version.
func (w *Worktree) FileIsStagedWith(ctx context.Context, path string, content step.DocString) (context.Context, error) {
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

// editors are the editors of each ecosystem a staging sentence names.
var editors = map[provider.Ecosystem]manifest.Editor{
	provider.EcosystemNPM:         manifest.NPMVersion,
	provider.EcosystemMaven:       manifest.MavenVersion,
	provider.EcosystemGo:          manifest.GoVersion,
	provider.EcosystemGoToolchain: manifest.GoToolchain,
}

// VersionIsStaged implements `Given the <ecosystem> version [in {{.path}}] is staged as
// {{.version}}`: the version eco sets in the manifest at path, or at the ecosystem's
// root manifest when path is "".
func (w *Worktree) VersionIsStaged(ctx context.Context, eco provider.Ecosystem, path, version string) (context.Context, error) {
	e, ok := editors[eco]
	if !ok {
		return ctx, fmt.Errorf("%s: %w: %q", w.cfg.Prefix, errUnknownEcosystem, eco)
	}
	if path == "" {
		path = e.Path
	}
	return ctx, w.stageVersion(ctx, e, path, version)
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
