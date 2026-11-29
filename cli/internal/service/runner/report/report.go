// Package report writes a run's report folder as the run's events arrive.
package report

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
	pkgfs "github.com/raitonbl/sauron/cli/pkg/fs"
)

// Writer is the subscriber that writes the run's report as its events arrive: it
// applies each event to its service.RunState and rewrites whole the files the RunChange names,
// the run's overview.yaml, and each changed scenario's scenario.yaml and bdd.txt. A file that
// cannot be written fails the run, never a scenario: the first error is kept for Err, and
// the writing goes on.
type Writer struct {
	dirs     Directories
	state    service.RunState
	settings reportSettings
	err      error
}

// NewWriter makes path, with its parents, or takes it when it is empty: a run
// never mixes its report with another's.
func NewWriter(path string, planned []service.PlannedScenario, plugins []service.Plugin, build config.BuildInfo, cfg config.Configuration) (*Writer, error) {
	if err := pkgfs.CheckEmptyDir(path); err != nil {
		if errors.Is(err, pkgfs.ErrDirNotEmpty) {
			return nil, fmt.Errorf("execution: report: %s is not empty: %w", path, fs.ErrExist)
		}
		return nil, fmt.Errorf("execution: report: %w", err)
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return nil, fmt.Errorf("execution: report: %w", err)
	}
	reported := make([]reportPlugin, 0, len(plugins))
	for _, p := range plugins {
		reported = append(reported, reportPlugin{Alias: p.Alias, Name: p.Name, Version: p.Version, File: p.File})
	}
	return &Writer{
		dirs: NewDirectories(path, planned),
		settings: reportSettings{
			Parameters:         cfg.Parameters,
			MaximumConcurrency: cfg.Concurrency,
			Sauron:             reportBuild{Version: build.Version, Hash: build.Hash},
			Plugins:            reported,
			Configuration:      cfg.Public(),
		},
	}, nil
}

// Consume applies every event until events closes. Run it on a goroutine of its own (Bus.Attach).
func (w *Writer) Consume(events <-chan event.Envelope[service.Event]) {
	for env := range events {
		w.apply(env.Event)
	}
}

// Err is the first error of a write. Read it once Consume returned.
func (w *Writer) Err() error {
	return w.err
}

// apply gives RunFinishedEvent the first error of a write, so overview.yaml fails the run as Err
// does. Every scenario's files are written from the run's start on.
func (w *Writer) apply(e service.Event) {
	if finished, ok := e.(service.RunFinishedEvent); ok && w.err != nil {
		finished.Err = errors.Join(finished.Err, w.err)
		e = finished
	}
	change := w.state.Apply(e)
	if change.Execution || change.Counts || change.ScenarioState {
		w.keep(w.writeYAML(filepath.Join(w.dirs.root, "overview.yaml"), w.executionReportOf(&w.state, w.settings)))
	}
	for _, sc := range change.Scenarios {
		folder := w.dirs.Of(sc.Scenario)
		w.keep(w.writeYAML(filepath.Join(folder, "scenario.yaml"), w.scenarioReportOf(&w.state, sc)))
		if change.Activity {
			continue
		}
		w.keep(w.writeFile(filepath.Join(folder, "bdd.txt"), []byte(w.bddOf(sc))))
	}
}

func (w *Writer) keep(err error) {
	if err != nil && w.err == nil {
		w.err = fmt.Errorf("execution: report: %w", err)
	}
}

func (w *Writer) writeYAML(path string, v any) error {
	content, err := w.encodeYAML(v)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return w.writeFile(path, content)
}

func (w *Writer) encodeYAML(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err //nolint:wrapcheck // writeYAML wraps it
	}
	if err := enc.Close(); err != nil {
		return nil, err //nolint:wrapcheck // writeYAML wraps it
	}
	return b.Bytes(), nil
}

func (w *Writer) writeFile(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	// A reader sees either the old file or the new one, never half of it.
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("write: %w", err)
	}
	if err := w.writeAndRename(f, path, content); err != nil {
		_ = os.Remove(f.Name())
		return fmt.Errorf("write: %w", err)
	}
	return nil
}

func (w *Writer) writeAndRename(f *os.File, path string, content []byte) error {
	_, err := f.Write(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0o644)
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	return err //nolint:wrapcheck // writeFile wraps it
}
