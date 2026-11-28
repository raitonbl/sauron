package execution

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/service"
)

// reportDirectoryWriter is the monitor that writes the run's report as its events arrive: it
// applies each event to its service.RunState and rewrites whole the files the RunChange names,
// the run's overview.yaml, and each changed scenario's scenario.yaml and bdd.txt. A file that
// cannot be written fails the run, never a scenario: the first error is kept for Close, and
// the writing goes on.
type reportDirectoryWriter struct {
	dirs     scenarioDirectories
	files    scenarioTelemetryFileOpener
	state    service.RunState
	settings reportSettings
	err      error
}

// newReportDirectoryWriter makes dir, with its parents, or takes it when it is empty: a run
// never mixes its report with another's.
func newReportDirectoryWriter(dir string, planned []service.PlannedScenario, build config.BuildInfo, cfg config.Configuration, router telemetryFileRouter) (*reportDirectoryWriter, error) {
	entries, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("execution: report: %w", err)
	case len(entries) > 0:
		return nil, fmt.Errorf("execution: report: %s is not empty: %w", dir, fs.ErrExist)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("execution: report: %w", err)
	}
	plugins := make([]reportPlugin, 0, len(cfg.Plugins))
	for alias, p := range cfg.Plugins {
		plugins = append(plugins, reportPlugin{Alias: alias, File: p.File})
	}
	slices.SortFunc(plugins, func(a, b reportPlugin) int { return strings.Compare(a.Alias, b.Alias) })
	dirs := newScenarioDirectories(dir, planned)
	return &reportDirectoryWriter{
		dirs:  dirs,
		files: scenarioTelemetryFileOpener{router: router, dirs: dirs, open: map[string]string{}},
		settings: reportSettings{
			Parameters:         cfg.Parameters,
			MaximumConcurrency: cfg.Concurrency(),
			Sauron:             reportBuild{Version: build.Version, Hash: build.Hash},
			Plugins:            plugins,
			Configuration:      cfg.Public(),
		},
	}, nil
}

// Notify gives RunFinished the first error of a write, so overview.yaml fails the run as Close
// does. Every scenario's files are written from the run's start on.
func (w *reportDirectoryWriter) Notify(e service.Event) {
	if finished, ok := e.(service.RunFinished); ok && w.err != nil {
		finished.Err = errors.Join(finished.Err, w.err)
		e = finished
	}
	w.keep(w.files.notify(e))
	change := w.state.Apply(e)
	if change.Execution || change.Counts || change.ScenarioState {
		w.keep(writeYAML(filepath.Join(w.dirs.root, "overview.yaml"), executionReportOf(&w.state, w.settings)))
	}
	for _, sc := range change.Scenarios {
		dir := w.dirs.of(sc.Scenario)
		w.keep(writeYAML(filepath.Join(dir, "scenario.yaml"), scenarioReportOf(&w.state, sc)))
		if change.Facts {
			continue
		}
		w.keep(writeFile(filepath.Join(dir, "bdd.txt"), []byte(bddOf(sc))))
	}
}

func (w *reportDirectoryWriter) keep(err error) {
	if err != nil && w.err == nil {
		w.err = fmt.Errorf("execution: report: %w", err)
	}
}

// Close gives the first error of a write.
func (w *reportDirectoryWriter) Close() error {
	return w.err
}

type telemetryFileRouter interface {
	Open(traceID, dir string) error
	Close(traceID string) error
}

// scenarioTelemetryFileOpener has the router open the run's telemetry files at the report's
// root once the run starts, which telemetry closes once it stops, and a scenario's in its
// folder while it runs. A scenario with no trace id has none.
type scenarioTelemetryFileOpener struct {
	router telemetryFileRouter
	dirs   scenarioDirectories
	// open is the trace id of each scenario whose files are open, by Location.
	open map[string]string
}

func (o scenarioTelemetryFileOpener) notify(e service.Event) error {
	switch e := e.(type) {
	case service.RunStarted:
		return o.router.Open("", o.dirs.root)
	case service.ScenarioStarted:
		if e.TraceID == "" {
			return nil
		}
		if err := o.router.Open(e.TraceID, o.dirs.of(e.Scenario)); err != nil {
			return err
		}
		o.open[e.Scenario.Location()] = e.TraceID
	case service.ScenarioFinished:
		location := e.Result.Scenario.Location()
		traceID, ok := o.open[location]
		if !ok {
			return nil
		}
		delete(o.open, location)
		return o.router.Close(traceID)
	}
	return nil
}

func writeYAML(path string, v any) error {
	content, err := encodeYAML(v)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return writeFile(path, content)
}

func encodeYAML(v any) ([]byte, error) {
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

func writeFile(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	// A reader sees either the old file or the new one, never half of it.
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("write: %w", err)
	}
	if err := writeAndRename(f, path, content); err != nil {
		_ = os.Remove(f.Name())
		return fmt.Errorf("write: %w", err)
	}
	return nil
}

func writeAndRename(f *os.File, path string, content []byte) error {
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
