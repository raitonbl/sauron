package execution

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	gherkin "github.com/cucumber/gherkin/go/v42"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/delfimarime/sauron/cli/internal/service"
)

var (
	errBoom = errors.New("boom")
	errHook = errors.New("hook failed")
	errOpen = errors.New("permission denied")
)

var noopTracer = noop.NewTracerProvider().Tracer("")

// localFiles stands in for service/discovery, which this package must not import: it gives
// the feature file at a path, or the ones directly in a folder read as a book, and parses
// each one as newFeature does.
type localFiles struct{}

func (localFiles) Discover(_ context.Context, path string) ([]service.Source, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("discovery: %w", err)
	}
	if !info.IsDir() {
		return []service.Source{{Path: path}}, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("discovery: %w", err)
	}
	var sources []service.Source
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".feature" {
			sources = append(sources, service.Source{Path: filepath.Join(path, e.Name()), Book: filepath.Base(path)})
		}
	}
	return sources, nil
}

// Parse puts each scenario in the group of its first group tag, and reports no group error.
func (localFiles) Parse(_ context.Context, src service.Source) (service.Feature, error) {
	content, err := os.ReadFile(src.Path)
	if err != nil {
		return service.Feature{}, fmt.Errorf("parser: %w", err)
	}
	var next int
	newID := func() string {
		next++
		return strconv.Itoa(next)
	}
	doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(content), newID)
	if err != nil {
		return service.Feature{}, fmt.Errorf("parser: %s: %w", src.Path, err)
	}
	feature := service.Feature{Source: src, Contents: content, Pickles: gherkin.Pickles(*doc, src.Path, newID), Groups: map[string]string{}}
	for _, p := range feature.Pickles {
		for _, tag := range p.Tags {
			if g, ok := strings.CutPrefix(tag.Name, service.GroupTagPrefix); ok {
				feature.Groups[p.Id] = g
				break
			}
		}
	}
	return feature, nil
}

// writeFiles writes files, by slash-separated path, under a new temporary directory and
// returns it.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	return dir
}

// newFeature parses content as the feature file at path.
func newFeature(t *testing.T, path, content string) service.Feature {
	t.Helper()
	dir := writeFiles(t, map[string]string{path: content})
	feature, err := localFiles{}.Parse(t.Context(), service.Source{Path: filepath.Join(dir, path)})
	require.NoError(t, err)
	return feature
}

// lock leaves dir/locked holding a file it cannot lose, so removing dir fails, and returns
// the folder to unlock.
func lock(dir string) (string, error) {
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(locked, "f"), nil, 0o600); err != nil {
		return "", err
	}
	return locked, os.Chmod(locked, 0o500)
}

// requireLockable skips the test where lock does not stop a removal (as root, or on a
// filesystem that ignores modes).
func requireLockable(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	locked, err := lock(dir)
	require.NoError(t, err)
	if os.RemoveAll(dir) == nil {
		t.Skip("a folder's mode does not stop a removal here")
	}
	require.NoError(t, os.Chmod(locked, 0o700))
}

// recordEvents is a monitor that keeps every event it is notified of, from any goroutine,
// and a function giving the events kept so far.
func recordEvents() (service.Monitor, func() []service.Event) {
	var (
		mu     sync.Mutex
		events []service.Event
	)
	monitor := service.MonitorFunc(func(e service.Event) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, e)
	})
	return monitor, func() []service.Event {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(events)
	}
}

// resultsOf keeps the results of events' ScenarioFinished, in the order written.
func resultsOf(events []service.Event) []service.ScenarioResult {
	var results []service.ScenarioResult
	for _, e := range events {
		if finished, ok := e.(service.ScenarioFinished); ok {
			results = append(results, finished.Result)
		}
	}
	slices.SortStableFunc(results, writtenOrder)
	return results
}

// traceIDsOf keeps the trace ids of events' ScenarioStarted, in the order sent.
func traceIDsOf(events []service.Event) []string {
	var ids []string
	for _, e := range events {
		if started, ok := e.(service.ScenarioStarted); ok {
			ids = append(ids, started.TraceID)
		}
	}
	return ids
}

// wantFeature is a feature file's result: its source, under the test's folder, and its
// scenarios' names and outcomes, in order.
type wantFeature struct {
	source    service.Source
	scenarios []string
	outcomes  []service.Outcome
}

func featuresOf(dir string, results []service.FeatureResult) []wantFeature {
	got := make([]wantFeature, 0, len(results))
	for _, r := range results {
		source := r.Source
		source.Path, _ = filepath.Rel(dir, source.Path)
		source.Path = filepath.ToSlash(source.Path)
		f := wantFeature{source: source}
		for _, s := range r.Scenarios {
			if s.Scenario.Source != r.Source {
				f.scenarios = append(f.scenarios, "from another file: "+s.Scenario.Name)
				continue
			}
			f.scenarios = append(f.scenarios, s.Scenario.Name)
			f.outcomes = append(f.outcomes, s.Outcome)
		}
		got = append(got, f)
	}
	return got
}
