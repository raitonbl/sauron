package report

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
)

var benchmarkSizes = []int{100, 500, 1000}

func BenchmarkWriterConsume(b *testing.B) {
	for _, n := range benchmarkSizes {
		b.Run(fmt.Sprintf("scenarios=%d", n), func(b *testing.B) {
			events := runOfScenarios(b, n)
			planned := events[0].(service.RunStartedEvent).Scenarios
			var w *Writer
			var root string
			for b.Loop() {
				b.StopTimer()
				root = filepath.Join(b.TempDir(), "r")
				var err error
				w, err = NewWriter(root, planned, nil, config.BuildInfo{}, config.Configuration{})
				require.NoError(b, err)
				ch := envelopesOf(events...)
				b.StartTimer()
				w.Consume(ch)
			}
			require.NoError(b, w.Err())
			require.FileExists(b, filepath.Join(root, "overview.yaml"))
		})
	}
}

func BenchmarkWriterOverview(b *testing.B) {
	for _, n := range benchmarkSizes {
		b.Run(fmt.Sprintf("scenarios=%d", n), func(b *testing.B) {
			events := runOfScenarios(b, n)
			run := events[0].(service.RunStartedEvent)
			w, err := NewWriter(filepath.Join(b.TempDir(), "r"), run.Scenarios, nil, config.BuildInfo{}, config.Configuration{})
			require.NoError(b, err)
			w.apply(run)
			for b.Loop() {
				w.keep(w.writeYAML(filepath.Join(w.dirs.root, "overview.yaml"), w.executionReportOf(&w.state, w.settings)))
			}
			require.NoError(b, w.Err())
		})
	}
}

// runOfScenarios is the events of a run of scenarios scenarios, in files of five scenarios of ten steps each.
func runOfScenarios(tb testing.TB, scenarios int) []service.Event {
	tb.Helper()
	at := func(s int) time.Time {
		return time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC).Add(time.Duration(s) * time.Second)
	}
	var features []service.FeatureFile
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
	plannedFeatures, planned := plannedOf(features)
	events := []service.Event{service.RunStartedEvent{RunID: "run", Name: "bench", Path: "features", At: at(0), Features: plannedFeatures, Scenarios: planned}}
	tick := 1
	for _, f := range features {
		for _, p := range f.Pickles {
			s := service.Pickle{Source: f.Source, Pickle: p}
			events = append(events, service.ScenarioStartedEvent{Scenario: s, TraceID: "trace", At: at(tick)})
			for i := range 10 {
				events = append(events,
					service.StepStartedEvent{Scenario: s, Index: i, SpanID: "span", At: at(tick)},
					service.StepFinishedEvent{Scenario: s, Index: i, Status: service.StepStatusPassed, At: at(tick + 1)},
				)
			}
			events = append(events, service.ScenarioFinishedEvent{
				Result: service.ScenarioResult{Scenario: s, Outcome: service.OutcomePassed, Step: 10, StepStatus: service.StepStatusPassed, Duration: 10 * time.Second},
				At:     at(tick + 2),
			})
			tick += 3
		}
	}
	return append(events, service.RunFinishedEvent{At: at(tick)})
}
