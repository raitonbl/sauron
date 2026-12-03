package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

// A second change to a file builds on the first and keeps the version first staged against.
func (w *Worktree) FileIsStagedWith(ctx context.Context, path string, content step.DocString) (context.Context, error) {
	ref, err := w.stagingRef()
	if err != nil {
		return ctx, err
	}
	c, ok := w.staged(path)
	if !ok {
		if c, err = w.statChange(ctx, path, ref); err != nil {
			return ctx, err
		}
	}
	c.Content = content.Content
	w.stage(c)
	return ctx, nil
}

func (w *Worktree) statChange(ctx context.Context, path, ref string) (Change, error) {
	s, ok := w.host.(worktreeStater)
	if !ok {
		return Change{Path: path}, nil
	}
	f, err := s.Stat(ctx, path, ref)
	if err != nil {
		return Change{}, err
	}
	return Change{Path: path, Exists: f.Exists, Version: f.Version}, nil
}

var editors = map[service.ManifestEcosystem]manifestEditor{
	service.ManifestEcosystemNPM:         npmVersionEditor,
	service.ManifestEcosystemMaven:       mavenVersionEditor,
	service.ManifestEcosystemGo:          goVersionEditor,
	service.ManifestEcosystemGoToolchain: goToolchainEditor,
}

func (w *Worktree) VersionIsStaged(ctx context.Context, eco service.ManifestEcosystem, path, version string) (context.Context, error) {
	e, ok := editors[eco]
	if !ok {
		return ctx, w.errorf(service.ErrUnknownEcosystem, "%q", eco)
	}
	if path == "" {
		path = e.Path
	}
	return ctx, w.stageVersion(ctx, e, path, version)
}

// The manifest must exist; nothing is staged unless every edit succeeds.
func (w *Worktree) stageVersion(ctx context.Context, e manifestEditor, manifest, version string) error {
	ref, err := w.stagingRef()
	if err != nil {
		return err
	}
	c, err := w.stagedOrRead(ctx, e, manifest, ref)
	if err != nil {
		return err
	}
	changes, err := w.versionChanges(ctx, e, c, ref, version)
	if err != nil {
		return err
	}
	for _, c := range changes {
		w.stage(c)
	}
	return nil
}

// A companion that does not exist is skipped, with its own companions.
func (w *Worktree) versionChanges(ctx context.Context, e manifestEditor, c Change, ref, version string) ([]Change, error) {
	edited, err := e.Edit([]byte(c.Content), version)
	if err != nil {
		return nil, fmt.Errorf("%s: %s in %q: %w", w.prefix, e.Name, c.Path, err)
	}
	c.Content = string(edited)
	changes := []Change{c}
	for _, o := range e.Companions {
		companion, err := w.stagedOrRead(ctx, o, w.siblingPath(c.Path, o.Path), ref)
		if errors.Is(err, ErrFileNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		more, err := w.versionChanges(ctx, o, companion, ref, version)
		if err != nil {
			return nil, err
		}
		changes = append(changes, more...)
	}
	return changes, nil
}

func (w *Worktree) stagedOrRead(ctx context.Context, e manifestEditor, p, ref string) (Change, error) {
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
	if err := w.host.RequireProject(); err != nil {
		return "", err
	}
	b, err := w.workingBranch()
	if err != nil {
		return "", err
	}
	return b.readRef(), nil
}

func (w *Worktree) stage(c Change) {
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
