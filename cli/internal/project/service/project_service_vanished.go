package service

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"slices"

	"go.uber.org/zap"
)

// Deletes the executions of every project that has no folder in home and no running execution. Only the folder
// counts, never the index: a project whose index was deleted is still there. A home whose projects folder cannot be
// opened is left alone, since every project would look vanished. Nothing here fails the start.
func (s *projectService) removeVanishedExecutions(context.Context) error {
	projects, err := s.openProjects()
	if err != nil {
		s.logger.Warn("the executions of vanished projects were not looked for", zap.Error(err))
		return nil
	}
	defer func() { _ = projects.Close() }()
	all, _ := s.executions.List()
	counts := map[string]int{}
	for _, e := range all {
		if e.Project != "" {
			counts[e.Project]++
		}
	}
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		if _, err := projects.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		s.logger.Info("deleting the executions of a project whose folder vanished", zap.String("project", name), zap.Int("executions", counts[name]))
		if err := s.executions.RemoveProject(name, nil); err != nil {
			s.logger.Warn("the executions of a vanished project were kept", zap.String("project", name), zap.Error(err))
		}
	}
	return nil
}
