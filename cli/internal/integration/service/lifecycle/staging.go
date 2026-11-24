package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// A WorktreeStater host is asked whether the file exists, and in which version. A second change
// to a file builds on the first and keeps the version first staged against.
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

func (w *Worktree) stat(ctx context.Context, path, ref string) (Change, error) {
	s, ok := w.host.(WorktreeStater)
	if !ok {
		return Change{Path: path}, nil
	}
	f, err := s.Stat(ctx, path, ref)
	if err != nil {
		return Change{}, err
	}
	return Change{Path: path, Exists: f.Exists, Version: f.Version}, nil
}

var editors = map[service.Ecosystem]manifestEditor{
	service.EcosystemNPM:         npmVersionEditor,
	service.EcosystemMaven:       mavenVersionEditor,
	service.EcosystemGo:          goVersionEditor,
	service.EcosystemGoToolchain: goToolchainEditor,
}

// An empty path is the ecosystem's root manifest.
func (w *Worktree) VersionIsStaged(ctx context.Context, eco service.Ecosystem, path, version string) (context.Context, error) {
	e, ok := editors[eco]
	if !ok {
		return ctx, fmt.Errorf("%w: %q", service.ErrUnknownEcosystem, eco)
	}
	if path == "" {
		path = e.Path
	}
	return ctx, w.stageVersion(ctx, e, path, version)
}

// stageVersion stages the manifest at manifest with its version set by e, and each
// companion file of e that exists beside it. The manifest must exist; either is read as
// staged, or else from the branch. Nothing is staged unless every edit succeeds.
func (w *Worktree) stageVersion(ctx context.Context, e manifestEditor, manifest, version string) error {
	ref, err := w.stagingRef()
	if err != nil {
		return err
	}
	c, err := w.read(ctx, e, manifest, ref)
	if err != nil {
		return err
	}
	changes, err := w.edits(ctx, e, c, ref, version)
	if err != nil {
		return err
	}
	for _, c := range changes {
		w.withChange(c)
	}
	return nil
}

// edits returns the changes that set version in c with e, then in the files of e's
// companions. A companion that does not exist is skipped, with its own companions.
func (w *Worktree) edits(ctx context.Context, e manifestEditor, c Change, ref, version string) ([]Change, error) {
	edited, err := e.Edit([]byte(c.Content), version)
	if err != nil {
		return nil, fmt.Errorf("%s: %s in %q: %w", w.prefix, e.Name, c.Path, err)
	}
	c.Content = string(edited)
	changes := []Change{c}
	for _, o := range e.Companions {
		companion, err := w.read(ctx, o, beside(c.Path, o.Path), ref)
		if errors.Is(err, ErrFileNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		more, err := w.edits(ctx, o, companion, ref, version)
		if err != nil {
			return nil, err
		}
		changes = append(changes, more...)
	}
	return changes, nil
}

// read returns the file at p as staged, or else as read from ref.
func (w *Worktree) read(ctx context.Context, e manifestEditor, p, ref string) (Change, error) {
	if c, ok := w.staged(p); ok {
		return c, nil
	}
	f, err := w.host.Read(ctx, p, ref)
	if err != nil {
		return Change{}, fmt.Errorf("%s: %s: %w", w.prefix, e.Name, err)
	}
	return Change{Path: p, Content: f.Content, Exists: true, Version: f.Version}, nil
}

func (w *Worktree) stagingRef() (string, error) {
	if err := w.host.Require(); err != nil {
		return "", err
	}
	b, err := w.workingBranch()
	if err != nil {
		return "", err
	}
	return b.readRef(), nil
}

func (w *Worktree) withChange(c Change) {
	i := slices.IndexFunc(w.changes, func(o Change) bool { return o.Path == c.Path })
	if i < 0 {
		w.changes = append(w.changes, c)
		return
	}
	w.changes[i] = c
}

func (w *Worktree) staged(path string) (Change, bool) {
	i := slices.IndexFunc(w.changes, func(c Change) bool { return c.Path == path })
	if i < 0 {
		return Change{}, false
	}
	return w.changes[i], true
}
