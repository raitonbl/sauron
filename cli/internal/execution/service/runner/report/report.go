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
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/pkg/event"
	pkgfs "github.com/raitonbl/sauron/cli/pkg/fs"
)

// Applies each event to its run state and rewrites whole the files the changes name: each changed scenario's
// scenario.yaml and bdd.txt, and overview.yaml, once it has caught up with its events and at the run's end; a
// scenario's files also when it finishes. A file that cannot be written fails the run, never a scenario: the first
// error is kept for Err.
type Writer struct {
	root        string
	state       model.RunState
	settings    reportSettings
	overviewDue bool
	// The scenarios whose files are behind their state; true when bdd.txt is due too, not scenario.yaml alone.
	scenariosDue map[*model.ScenarioState]bool
	err          error
}

// Creates path with its parents; a non-empty path is refused, so a run never mixes its report with another's.
func NewWriter(path string, plugins []model.Plugin, build config.BuildInfo, cfg config.Configuration) (*Writer, error) {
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
		root:         path,
		scenariosDue: map[*model.ScenarioState]bool{},
		settings: reportSettings{
			Parameters:         cfg.Parameters,
			PresetParameters:   cfg.PresetParameters,
			MaximumConcurrency: cfg.Concurrency,
			Sauron:             reportBuild{Version: build.Version, Hash: build.Hash},
			Plugins:            reported,
			Configuration:      cfg.Public(),
		},
	}, nil
}

// Applies every event until events closes. Run it as a task of its own (Bus.Attach).
func (w *Writer) Consume(events <-chan event.Envelope[model.Event]) {
	for env := range events {
		w.apply(env.Event)
		// While events are queued the writer is behind, and a rewrite then would be overwritten
		// before anyone reads it: the files are current whenever the writer has caught up, and exact at the end.
		if len(events) == 0 {
			w.flush()
		}
	}
	w.flush()
}

// The first error of a write. Read it once Consume returned.
func (w *Writer) Err() error {
	return w.err
}

// RunFinishedEvent takes the first write error, so a scenario's files or overview.yaml fail the run as Err does.
func (w *Writer) apply(e model.Event) {
	finished, runFinished := e.(model.RunFinishedEvent)
	if runFinished {
		w.writeScenarios()
		if w.err != nil {
			finished.Err = errors.Join(finished.Err, w.err)
			e = finished
		}
	}
	change := w.state.Apply(e)
	if change.RunChanged || change.CountsChanged || change.ScenarioStatesChanged {
		w.overviewDue = true
	}
	if runFinished && w.overviewDue {
		w.writeOverview()
	}
	for _, sc := range change.Scenarios {
		w.scenariosDue[sc] = w.scenariosDue[sc] || !change.ActivityChanged
	}
	// A finished scenario's files are exact without waiting for the writer to catch up.
	if _, scenarioFinished := e.(model.ScenarioFinishedEvent); scenarioFinished || runFinished {
		for _, sc := range change.Scenarios {
			w.writeScenario(sc)
		}
	}
}

func (w *Writer) flush() {
	w.writeScenarios()
	if w.overviewDue {
		w.writeOverview()
	}
}

func (w *Writer) writeScenarios() {
	for sc := range w.scenariosDue {
		w.writeScenario(sc)
	}
}

func (w *Writer) writeScenario(sc *model.ScenarioState) {
	bddDue, due := w.scenariosDue[sc]
	if !due {
		return
	}
	delete(w.scenariosDue, sc)
	folder := filepath.Join(w.root, filepath.FromSlash(sc.Directory))
	w.keepFirstError(w.writeYAML(filepath.Join(folder, "scenario.yaml"), w.scenarioReportOf(&w.state, sc)))
	if bddDue {
		w.keepFirstError(w.writeFileAtomically(filepath.Join(folder, "bdd.txt"), []byte(w.bddOf(sc))))
	}
}

func (w *Writer) writeOverview() {
	w.overviewDue = false
	w.keepFirstError(w.writeYAML(filepath.Join(w.root, "overview.yaml"), w.executionReportOf(&w.state, w.settings)))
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
	if err := pkgfs.WriteFileAtomic(path, content, 0o644); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}
