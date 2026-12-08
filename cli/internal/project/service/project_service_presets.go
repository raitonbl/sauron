package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
)

// What a preset file holds before its first value.
const newPresetFile = "apiVersion: sauron.raitonbl.github.io/v1\nkind: Preset\nspec:\n"

func (s *projectService) SavePreset(ctx context.Context, name, preset string, changes []execservice.ValueChange) error {
	return s.inContent(ctx, name, func(dir *os.Root) error {
		file, err := findOne(dir, presetFiles(preset))
		if err != nil {
			return fmt.Errorf("project: %s: %w", name, err)
		}
		return editValueFile(dir, name, file, preset+presetSuffixes[0], newPresetFile, changes)
	})
}

func (s *projectService) RenamePreset(ctx context.Context, name, from, to string) error {
	return s.inContent(ctx, name, func(dir *os.Root) error {
		file, err := findOne(dir, presetFiles(from))
		if file == "" {
			return execservice.ErrPresetNotFound
		}
		if err != nil {
			return fmt.Errorf("project: %s: %w", name, err)
		}
		if taken, err := findOne(dir, presetFiles(to)); taken != "" || err != nil {
			return execservice.ErrPresetExists
		}
		if err := dir.Rename(file, to+strings.TrimPrefix(file, from)); err != nil {
			return fmt.Errorf("project: rename %s: %w", file, err)
		}
		return nil
	})
}

func (s *projectService) RemovePreset(ctx context.Context, name, preset string) error {
	return s.inContent(ctx, name, func(dir *os.Root) error {
		file, err := findOne(dir, presetFiles(preset))
		if file == "" {
			return execservice.ErrPresetNotFound
		}
		if err != nil {
			return fmt.Errorf("project: %s: %w", name, err)
		}
		if err := dir.Remove(file); err != nil {
			return fmt.Errorf("project: remove %s: %w", file, err)
		}
		return nil
	})
}

// Runs f on name's folder of files, a Git project's sub-path of its clone, opened through the projects root so that no
// link leads a write out of home. It holds the values' lock, and a Git project's clone lock.
func (s *projectService) inContent(ctx context.Context, name string, f func(dir *os.Root) error) error {
	s.values.Lock()
	defer s.values.Unlock()
	e, err := s.lookup(name)
	if err != nil {
		return err
	}
	run := func() error {
		projects, err := s.openProjects()
		if err != nil {
			return err
		}
		defer func() { _ = projects.Close() }()
		sub := name
		if e.SubPath != "" {
			sub = filepath.Join(name, filepath.FromSlash(e.SubPath))
		}
		dir, err := projects.OpenRoot(sub)
		if err != nil {
			return fmt.Errorf("%w: %w", execservice.ErrProjectNotFound, err)
		}
		defer func() { _ = dir.Close() }()
		return f(dir)
	}
	if e.Kind == execmodel.ProjectKindGit {
		return s.underLock(ctx, e.Path, run)
	}
	return run()
}

func presetFiles(preset string) []string {
	files := make([]string, len(presetSuffixes))
	for i, suffix := range presetSuffixes {
		files[i] = preset + suffix
	}
	return files
}
