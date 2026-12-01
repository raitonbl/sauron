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

// Applies each event to its run state and rewrites whole the files the change names: each changed scenario's
// scenario.yaml and bdd.txt, and overview.yaml once it has caught up with its events and at the run's end.
// A file that cannot be written fails the run, never a scenario: the first error is kept for Err.
type Writer struct {
	dirs        ScenarioDirectories
	state       service.RunState
	settings    reportSettings
	overviewDue bool
	err         error
}

// Creates path with its parents; a non-empty path is refused, so a run never mixes its report with another's.
func NewWriter(path string, planned []service.Scenario, plugins []service.Plugin, build config.BuildInfo, cfg config.Configuration) (*Writer, error) {
	if err := pkgfs.CheckEmptyDir(path); err != nil {
		if errors.Is(err, pkgfs.ErrDirNotEmpty) {
			return nil, fmt.Errorf("runner: report: %s is not empty: %w", path, fs.ErrExist)
		}
		return nil, fmt.Errorf("runner: report: %w", err)
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return nil, fmt.Errorf("runner: report: %w", err)
	}
	reported := make([]reportPlugin, 0, len(plugins))
	for _, p := range plugins {
		reported = append(reported, reportPlugin{Alias: p.Alias, Name: p.Name, Version: p.Version, File: p.File})
	}
	return &Writer{
		dirs: NewScenarioDirectories(path, planned),
		settings: reportSettings{
			Parameters:         cfg.Parameters,
			MaximumConcurrency: cfg.Concurrency,
			Sauron:             reportBuild{Version: build.Version, Hash: build.Hash},
			Plugins:            reported,
			Configuration:      cfg.Public(),
		},
	}, nil
}

// Applies every event until events closes. Run it as a task of its own (Bus.Attach).
func (w *Writer) Consume(events <-chan event.Envelope[service.Event]) {
	for env := range events {
		w.apply(env.Event)
		// While events are queued the writer is behind, and a rewrite then would be overwritten
		// before anyone reads it: the file is current whenever the writer has caught up, and exact at the end.
		if w.overviewDue && len(events) == 0 {
			w.writeOverview()
		}
	}
	if w.overviewDue {
		w.writeOverview()
	}
}

// The first error of a write. Read it once Consume returned.
func (w *Writer) Err() error {
	return w.err
}

// RunFinishedEvent takes the first write error, so overview.yaml fails the run as Err does.
func (w *Writer) apply(e service.Event) {
	if finished, ok := e.(service.RunFinishedEvent); ok && w.err != nil {
		finished.Err = errors.Join(finished.Err, w.err)
		e = finished
	}
	change := w.state.Apply(e)
	if change.RunChanged || change.CountsChanged || change.ScenarioStatesChanged {
		w.overviewDue = true
	}
	if _, ok := e.(service.RunFinishedEvent); ok && w.overviewDue {
		w.writeOverview()
	}
	for _, sc := range change.Scenarios {
		folder := w.dirs.Of(sc.Pickle)
		w.keepFirstError(w.writeYAML(filepath.Join(folder, "scenario.yaml"), w.scenarioReportOf(&w.state, sc)))
		if change.ActivityChanged {
			continue
		}
		w.keepFirstError(w.writeFileAtomically(filepath.Join(folder, "bdd.txt"), []byte(w.bddOf(sc))))
	}
}

func (w *Writer) writeOverview() {
	w.overviewDue = false
	w.keepFirstError(w.writeYAML(filepath.Join(w.dirs.root, "overview.yaml"), w.executionReportOf(&w.state, w.settings)))
}

func (w *Writer) keepFirstError(err error) {
	if err != nil && w.err == nil {
		w.err = fmt.Errorf("runner: report: %w", err)
	}
}

func (w *Writer) writeYAML(path string, v any) error {
	content, err := w.encodeYAML(v)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return w.writeFileAtomically(path, content)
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

func (w *Writer) writeFileAtomically(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("write: %w", err)
	}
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
	return err //nolint:wrapcheck // writeFileAtomically wraps it
}
