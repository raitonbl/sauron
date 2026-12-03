package report

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

var benchmarkSizes = []int{100, 500, 1000}

func BenchmarkWriterConsume(b *testing.B) {
	for _, n := range benchmarkSizes {
		b.Run(fmt.Sprintf("scenarios=%d", n), func(b *testing.B) {
			events := runOfScenarios(b, n)
			var w *Writer
			var root string
			for b.Loop() {
				b.StopTimer()
				root = filepath.Join(b.TempDir(), "r")
				var err error
				w, err = NewWriter(root, nil, config.BuildInfo{}, config.Configuration{})
				require.NoError(b, err)
				ch := envelopesOf(events...)
				b.StartTimer()
				w.Consume(ch)
			}
			require.NoError(b, w.Err())
			require.FileExists(b, filepath.Join(root, "overview.yaml"))
		})
	}
	// One event at a time through an unbuffered channel: the writer is never behind.
	b.Run("scenarios=500/paced", func(b *testing.B) {
		events := runOfScenarios(b, 500)
		var w *Writer
		var root string
		for b.Loop() {
			b.StopTimer()
			root = filepath.Join(b.TempDir(), "r")
			var err error
			w, err = NewWriter(root, nil, config.BuildInfo{}, config.Configuration{})
			require.NoError(b, err)
			ch := make(chan event.Envelope[model.Event])
			go func() {
				defer close(ch)
				for _, e := range events {
					ch <- event.Envelope[model.Event]{Event: e}
				}
			}()
			b.StartTimer()
			w.Consume(ch)
		}
		require.NoError(b, w.Err())
		require.FileExists(b, filepath.Join(root, "overview.yaml"))
	})
}

func BenchmarkWriterOverview(b *testing.B) {
	for _, n := range benchmarkSizes {
		b.Run(fmt.Sprintf("scenarios=%d", n), func(b *testing.B) {
			events := runOfScenarios(b, n)
			run := events[0].(model.RunStartedEvent)
			w, err := NewWriter(filepath.Join(b.TempDir(), "r"), nil, config.BuildInfo{}, config.Configuration{})
			require.NoError(b, err)
			w.apply(run)
			for b.Loop() {
				w.keepFirstError(w.writeYAML(filepath.Join(w.root, "overview.yaml"), w.executionReportOf(&w.state, w.settings)))
			}
			require.NoError(b, w.Err())
		})
	}
}

// Files of five scenarios of ten steps each.
func runOfScenarios(tb testing.TB, scenarios int) []model.Event {
	tb.Helper()
	at := func(s int) time.Time {
		return time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC).Add(time.Duration(s) * time.Second)
	}
	var features []model.FeatureFile
	for f := 0; f < scenarios/5; f++ {
		var content strings.Builder
		ids := make([]string, 0, 5)
		fmt.Fprintf(&content, "Feature: f%03d\n", f)
		for s := range 5 {
			ids = append(ids, fmt.Sprintf("S%05d", f*5+s))
			fmt.Fprintf(&content, "  Scenario: s%d\n", s)
			for i := range 10 {
				fmt.Fprintf(&content, "    Given step %d\n", i)
			}
		}
		path := fmt.Sprintf("features/f%03d.feature", f)
		features = append(features, plannedFeature(tb, path, content.String(), fmt.Sprintf("F%03d", f), ids...))
	}
	plannedFeatures, planned := featuresAndScenariosOf(features)
	events := []model.Event{model.RunStartedEvent{RunID: "run", Name: "bench", Path: "features", At: at(0), Features: plannedFeatures, Scenarios: planned}}
	tick := 1
	for _, f := range features {
		for _, p := range f.Pickles {
			s := model.SourcedPickle{Source: f.Source, Pickle: p}
			events = append(events, model.ScenarioStartedEvent{Scenario: s, TraceID: "trace", At: at(tick)})
			for i := range 10 {
				events = append(events,
					model.StepStartedEvent{Scenario: s, Index: i, SpanID: "span", At: at(tick)},
					model.StepFinishedEvent{Scenario: s, Index: i, Status: model.StepStatusPassed, At: at(tick + 1)},
				)
			}
			events = append(events, model.ScenarioFinishedEvent{
				Result: model.ScenarioResult{Scenario: s, Outcome: model.OutcomePassed, Duration: 10 * time.Second},
				At:     at(tick + 2),
			})
			tick += 3
		}
	}
	return append(events, model.RunFinishedEvent{At: at(tick)})
}
