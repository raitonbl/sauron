package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// The staging sentences read the files they change from the branch the scenario works
// on, or from its base while that branch is new, so the context must name the branch
// first. A second change to the same file builds on the first, and keeps the file as
// first staged against.

// FileIsStagedWith implements `Given the file "{string}" is staged with {docstring}`: the commit
// creates the file or replaces its whole content. A WorktreeStater host is asked whether the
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

// stat returns the change that writes path on ref, as a WorktreeStater host sees the file.
func (w *Worktree) stat(ctx context.Context, path, ref string) (Change, error) {
	s, ok := w.host.(WorktreeStater)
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
var editors = map[service.Ecosystem]ManifestEditor{
	service.EcosystemNPM:         NPMVersionEditor,
	service.EcosystemMaven:       MavenVersionEditor,
	service.EcosystemGo:          GoVersionEditor,
	service.EcosystemGoToolchain: GoToolchainEditor,
}

// VersionIsStaged implements `Given the <ecosystem> version [in "{string}"] is staged as
// "{string}"`: the version eco sets in the manifest at path, or at the ecosystem's
// root manifest when path is "".
func (w *Worktree) VersionIsStaged(ctx context.Context, eco service.Ecosystem, path, version string) (context.Context, error) {
	e, ok := editors[eco]
	if !ok {
		return ctx, fmt.Errorf("%s: %w: %q", w.cfg.Prefix, errUnknownEcosystem, eco)
	}
	if path == "" {
		path = e.Path
	}
	return ctx, w.stageVersion(ctx, e, path, version)
}

// stageVersion stages the manifest at manifest with its version set by e, and each
// companion file of e that exists beside it. The manifest must exist; either is read as
// staged, or else from the branch. Nothing is staged unless every edit succeeds.
func (w *Worktree) stageVersion(ctx context.Context, e ManifestEditor, manifest, version string) error {
	ref, err := w.stagingRef()
	if err != nil {
		return err
	}
	changes, err := w.edits(ctx, e, manifest, ref, version, true)
	if err != nil {
		return err
	}
	for _, c := range changes {
		w.withChange(c)
	}
	return nil
}

// edits returns the changes that set version in the file at p with e, then in the files
// of e's companions. An optional file that does not exist is skipped, with its companions.
func (w *Worktree) edits(ctx context.Context, e ManifestEditor, p, ref, version string, required bool) ([]Change, error) {
	c, ok, err := w.load(ctx, p, ref, required)
	if err != nil {
		return nil, fmt.Errorf("%s: %s: %w", w.cfg.Prefix, e.Name, err)
	}
	if !ok {
		return nil, nil
	}
	edited, err := e.Edit([]byte(c.Content), version)
	if err != nil {
		return nil, fmt.Errorf("%s: %s in %q: %w", w.cfg.Prefix, e.Name, p, err)
	}
	c.Content = string(edited)
	changes := []Change{c}
	for _, o := range e.Companions {
		more, err := w.edits(ctx, o, beside(p, o.Path), ref, version, false)
		if err != nil {
			return nil, err
		}
		changes = append(changes, more...)
	}
	return changes, nil
}

// load returns the file at p as staged, or else as read from ref. A file the host cannot
// read is an error, unless it is not required and the host says it does not exist.
func (w *Worktree) load(ctx context.Context, p, ref string, required bool) (Change, bool, error) {
	if c, ok := w.staged(p); ok {
		return c, true, nil
	}
	f, err := w.host.Read(ctx, p, ref)
	if err != nil {
		if !required && errors.Is(err, ErrFileNotFound) {
			return Change{}, false, nil
		}
		return Change{}, false, err //nolint:wrapcheck // the host's own error, already prefixed
	}
	return Change{Path: p, Content: f.Content, Exists: true, Version: f.Version}, true, nil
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
