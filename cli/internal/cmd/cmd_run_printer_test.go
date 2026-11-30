package cmd

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *lockedBuffer) readAndReset() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.buf.String()
	b.buf.Reset()
	return s
}

func printerScenario(line int64, name string) service.Scenario {
	p := tableScenario("books/smoke/a.feature", line, name, "", "Given a")
	p.FeatureID = "f1"
	return p
}

func printerRunStarted(planned ...service.Scenario) service.RunStartedEvent {
	e := runStartedEvent(planned...)
	e.Features = []service.Feature{{ID: "f1", Name: "A"}}
	return e
}

func printerScenarioFinished(p service.Scenario, o service.Outcome, d time.Duration) service.ScenarioFinishedEvent {
	return scenarioFinishedEvent(service.ScenarioResult{Scenario: p.Pickle, Outcome: o, Duration: d}, d)
}

func notifyAll(p *runPrinter, events ...service.Event) {
	for _, e := range events {
		p.notify(e)
	}
}

func TestRunPrinterConsume(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		a := printerScenario(3, "deploys")
		stream := []service.Event{
			printerRunStarted(a), scenarioStartedEvent(a, 0), printerScenarioFinished(a, service.OutcomePassed, 48*time.Second),
			service.RunFinishedEvent{At: epochPlus(48 * time.Second)},
		}
		events := make(chan event.Envelope[service.Event], len(stream))
		for _, e := range stream {
			events <- event.Envelope[service.Event]{Event: e}
		}
		close(events)
		var w bytes.Buffer
		p := newRunPrinter(&w, time.Minute, config.NewSecretMask(config.Configuration{}))
		defer p.Close()

		// Act
		p.Consume(events)

		// Assert
		assert.Equal(t, "sauron: RUNNING  1 scenario in 1 feature\nPASSED     deploys  books/smoke/a.feature:3  1/1  48s\n", w.String())
		assert.True(t, strings.HasPrefix(p.ClosingLine(), "sauron: COMPLETE  1 passed, 0 failed"), p.ClosingLine())
	})
}

func TestRunPrinterLines(t *testing.T) {
	a, b, c := printerScenario(3, "deploys"), printerScenario(9, "rolls back"), printerScenario(15, "publishes")
	tests := []struct {
		name   string
		mask   *config.SecretMask
		events []service.Event
		want   string
	}{
		{
			name:   "the run start gives the totals",
			events: []service.Event{printerRunStarted(a, b)},
			want:   "sauron: RUNNING  2 scenarios in 1 feature\n",
		},
		{
			name:   "one scenario is singular",
			events: []service.Event{printerRunStarted(a)},
			want:   "sauron: RUNNING  1 scenario in 1 feature\n",
		},
		{
			name: "a scenario start and a step write nothing",
			events: []service.Event{
				printerRunStarted(a), scenarioStartedEvent(a, 0), stepStartedEvent(a, 0, 0),
				stepFinishedEvent(a, 0, service.StepStatusPassed, nil, time.Second),
				service.ScenarioEngineActivityChangedEvent{Scenario: a.Pickle, At: epoch},
			},
			want: "sauron: RUNNING  1 scenario in 1 feature\n",
		},
		{
			name:   "a passed scenario",
			events: []service.Event{printerRunStarted(a, b), scenarioStartedEvent(a, 0), printerScenarioFinished(a, service.OutcomePassed, 48*time.Second)},
			want:   "sauron: RUNNING  2 scenarios in 1 feature\nPASSED     deploys  books/smoke/a.feature:3  1/2  48s\n",
		},
		{
			name: "one line per outcome",
			events: []service.Event{
				printerRunStarted(a, b, c),
				scenarioStartedEvent(a, 0), printerScenarioFinished(a, service.OutcomeFailed, 1200*time.Millisecond),
				scenarioStartedEvent(b, 0), printerScenarioFinished(b, service.OutcomeErrored, 400*time.Millisecond),
				printerScenarioFinished(c, service.OutcomeSkipped, 0),
			},
			want: "sauron: RUNNING  3 scenarios in 1 feature\n" +
				"FAILED     deploys  books/smoke/a.feature:3  1/3  1.2s\n" +
				"ERRORED    rolls back  books/smoke/a.feature:9  2/3  400ms\n" +
				"SKIPPED    publishes  books/smoke/a.feature:15  3/3  0s\n",
		},
		{
			name: "a cancelled scenario that never ran",
			events: []service.Event{
				printerRunStarted(a), printerScenarioFinished(a, service.OutcomeCancelled, 0),
			},
			want: "sauron: RUNNING  1 scenario in 1 feature\nCANCELLED  deploys  books/smoke/a.feature:3  1/1  0s\n",
		},
		{
			name: "draining",
			events: []service.Event{
				printerRunStarted(a, b, c),
				scenarioStartedEvent(a, 0), printerScenarioFinished(a, service.OutcomePassed, time.Second),
				scenarioStartedEvent(b, 0), runDrainingEvent(time.Second),
			},
			want: "sauron: RUNNING  3 scenarios in 1 feature\n" +
				"PASSED     deploys  books/smoke/a.feature:3  1/3  1s\n" +
				"sauron: DRAINING  1 running, 1/3 finished, 0s\n",
		},
		{
			name: "a second drain writes nothing",
			events: []service.Event{
				printerRunStarted(a), runDrainingEvent(0), runDrainingEvent(time.Second),
			},
			want: "sauron: RUNNING  1 scenario in 1 feature\nsauron: DRAINING  0 running, 0/1 finished, 0s\n",
		},
		{
			name: "the run's end writes nothing",
			events: []service.Event{
				printerRunStarted(a), scenarioStartedEvent(a, 0), printerScenarioFinished(a, service.OutcomePassed, time.Second),
				service.RunFinishedEvent{At: epochPlus(time.Second)},
			},
			want: "sauron: RUNNING  1 scenario in 1 feature\nPASSED     deploys  books/smoke/a.feature:3  1/1  1s\n",
		},
		{
			name:   "nothing before the run start",
			events: []service.Event{scenarioStartedEvent(a, 0), printerScenarioFinished(a, service.OutcomePassed, time.Second), runDrainingEvent(0)},
			want:   "",
		},
		{
			name: "a secret in the name is masked",
			mask: config.NewSecretMask(config.Configuration{Repository: config.Repository{Token: "s3cr3t"}}),
			events: []service.Event{
				printerRunStarted(printerScenario(3, "deploy s3cr3t")),
				scenarioStartedEvent(printerScenario(3, "deploy s3cr3t"), 0),
				printerScenarioFinished(printerScenario(3, "deploy s3cr3t"), service.OutcomePassed, time.Second),
			},
			want: "sauron: RUNNING  1 scenario in 1 feature\nPASSED     deploy ***  books/smoke/a.feature:3  1/1  1s\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				mask := tt.mask
				if mask == nil {
					mask = &config.SecretMask{}
				}
				var out lockedBuffer
				p := newRunPrinter(&out, time.Minute, mask)
				defer p.Close()

				// Act
				notifyAll(p, tt.events...)

				// Assert
				assert.Equal(t, tt.want, out.String())
			})
		})
	}
}

func TestRunPrinterHeartbeat(t *testing.T) {
	a, b, c := printerScenario(3, "deploys"), printerScenario(9, "rolls back"), printerScenario(15, "publishes")
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		var out lockedBuffer
		p := newRunPrinter(&out, time.Minute, &config.SecretMask{})
		defer p.Close()
		after := func(d time.Duration) string {
			time.Sleep(d)
			synctest.Wait()
			return out.readAndReset()
		}

		// Act and Assert
		assert.Empty(t, after(10*time.Minute))

		p.notify(printerRunStarted(a, b, c))
		assert.Equal(t, "sauron: RUNNING  3 scenarios in 1 feature\n", out.readAndReset())
		assert.Empty(t, after(59*time.Second))
		assert.Equal(t, "sauron: RUNNING  0 running, 0/3 finished, 1m0s\n", after(time.Second))

		// A line written restarts the timer.
		assert.Empty(t, after(10*time.Second))
		notifyAll(p, scenarioStartedEvent(a, 0), printerScenarioFinished(a, service.OutcomePassed, time.Second))
		assert.Equal(t, "PASSED     deploys  books/smoke/a.feature:3  1/3  1s\n", out.readAndReset())
		assert.Empty(t, after(59*time.Second))
		assert.Equal(t, "sauron: RUNNING  0 running, 1/3 finished, 2m10s\n", after(time.Second))

		p.notify(scenarioStartedEvent(b, 0))
		assert.Equal(t, "sauron: RUNNING  1 running, 1/3 finished, 3m10s\n", after(time.Minute))

		p.notify(runDrainingEvent(0))
		assert.Equal(t, "sauron: DRAINING  1 running, 1/3 finished, 3m10s\n", out.readAndReset())
		assert.Equal(t, "sauron: DRAINING  1 running, 1/3 finished, 4m10s\n", after(time.Minute))

		p.notify(service.RunFinishedEvent{At: epoch})
		assert.Empty(t, after(10*time.Minute))
	})
}

func TestRunPrinterHeartbeatStopsOnClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		var out lockedBuffer
		p := newRunPrinter(&out, time.Minute, &config.SecretMask{})
		p.notify(printerRunStarted(printerScenario(3, "deploys")))
		out.readAndReset()

		// Act
		p.Close()
		p.Close()
		time.Sleep(10 * time.Minute)
		synctest.Wait()

		// Assert
		assert.Empty(t, out.String())
	})
}

func TestRunPrinterCancelling(t *testing.T) {
	a, b := printerScenario(3, "deploys"), printerScenario(9, "rolls back")
	tests := []struct {
		name   string
		events []service.Event
		want   string
	}{
		{
			name:   "a cancel",
			events: []service.Event{printerRunStarted(a, b), scenarioStartedEvent(a, 0), service.RunCancellingEvent{At: epoch}},
			want:   "sauron: CANCELLING  1 running, 0/2 finished, 0s\n",
		},
		{
			name: "a drain then a cancel",
			events: []service.Event{
				printerRunStarted(a, b), scenarioStartedEvent(a, 0), runDrainingEvent(0), service.RunCancellingEvent{At: epoch},
			},
			want: "sauron: DRAINING  1 running, 0/2 finished, 0s\nsauron: CANCELLING  1 running, 0/2 finished, 0s\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				var out lockedBuffer
				p := newRunPrinter(&out, time.Minute, &config.SecretMask{})
				defer p.Close()

				// Act
				notifyAll(p, tt.events...)
				p.notify(service.RunCancellingEvent{At: epoch})
				lines := out.readAndReset()
				time.Sleep(time.Minute)
				synctest.Wait()

				// Assert
				assert.Equal(t, "sauron: RUNNING  2 scenarios in 1 feature\n"+tt.want, lines)
				assert.Equal(t, "sauron: CANCELLING  1 running, 0/2 finished, 1m0s\n", out.String())
			})
		})
	}
}

func TestRunPrinterCancellingAfterClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		var out lockedBuffer
		p := newRunPrinter(&out, time.Minute, &config.SecretMask{})
		p.notify(printerRunStarted(printerScenario(3, "deploys")))
		out.readAndReset()
		p.Close()

		// Act
		p.notify(service.RunCancellingEvent{At: epoch})

		// Assert
		assert.Empty(t, out.String())
	})
}

func TestRunPrinterClosingLine(t *testing.T) {
	a, b, c, d := printerScenario(3, "a"), printerScenario(9, "b"), printerScenario(15, "c"), printerScenario(21, "d")
	tests := []struct {
		name    string
		events  []service.Event
		elapsed time.Duration
		want    string
	}{
		{
			name: "before the start",
			want: "",
		},
		{
			name: "all passed",
			events: []service.Event{
				printerRunStarted(a, b, c),
				printerScenarioFinished(a, service.OutcomePassed, 0), printerScenarioFinished(b, service.OutcomePassed, 0),
				printerScenarioFinished(c, service.OutcomePassed, 0), service.RunFinishedEvent{At: epoch},
			},
			elapsed: 3 * time.Second,
			want:    "sauron: COMPLETE  3 passed, 0 failed  3s",
		},
		{
			name: "every outcome is counted",
			events: []service.Event{
				printerRunStarted(a, b, c, d),
				printerScenarioFinished(a, service.OutcomePassed, 0), printerScenarioFinished(b, service.OutcomeFailed, 0),
				printerScenarioFinished(c, service.OutcomeErrored, 0), printerScenarioFinished(d, service.OutcomeSkipped, 0),
				service.RunFinishedEvent{At: epoch},
			},
			elapsed: 12*time.Minute + 4*time.Second,
			want:    "sauron: FAILED  1 passed, 1 failed, 1 errored, 1 skipped  12m4s",
		},
		{
			name: "cancelled",
			events: []service.Event{
				printerRunStarted(a, b), service.RunCancellingEvent{At: epoch},
				printerScenarioFinished(a, service.OutcomePassed, 0), printerScenarioFinished(b, service.OutcomeCancelled, 0),
				service.RunFinishedEvent{At: epoch},
			},
			elapsed: time.Second,
			want:    "sauron: STOPPED  1 passed, 0 failed, 1 cancelled  1s",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				p := newRunPrinter(&lockedBuffer{}, time.Hour, &config.SecretMask{})
				defer p.Close()
				if len(tt.events) > 0 {
					p.notify(tt.events[0])
				}
				time.Sleep(tt.elapsed)

				// Act
				if len(tt.events) > 1 {
					notifyAll(p, tt.events[1:]...)
				}
				time.Sleep(time.Minute)
				got := p.ClosingLine()

				// Assert
				assert.Equal(t, tt.want, got)
			})
		})
	}
}

func TestFormatElapsed(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{d: 0, want: "0s"},
		{d: 400 * time.Millisecond, want: "400ms"},
		{d: 1240 * time.Millisecond, want: "1.2s"},
		{d: 48 * time.Second, want: "48s"},
		{d: 59960 * time.Millisecond, want: "1m0s"},
		{d: 12*time.Minute + 4500*time.Millisecond, want: "12m5s"},
		{d: 61 * time.Minute, want: "1h1m0s"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			// Arrange, Act
			got := (&runPrinter{}).formatElapsed(tt.d)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRunPrinterPlainText(t *testing.T) {
	a, b := printerScenario(3, "deploys"), printerScenario(9, "rolls back")
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		t.Setenv("TERM", "xterm-256color")
		var out lockedBuffer
		p := newRunPrinter(&out, time.Second, &config.SecretMask{})
		defer p.Close()

		// Act
		p.notify(printerRunStarted(a, b))
		p.notify(scenarioStartedEvent(a, 0))
		time.Sleep(3 * time.Second)
		notifyAll(p, printerScenarioFinished(a, service.OutcomeFailed, time.Second), runDrainingEvent(0),
			service.RunCancellingEvent{At: epoch}, printerScenarioFinished(b, service.OutcomeCancelled, 0),
			service.RunFinishedEvent{At: epoch})
		got := out.String() + p.ClosingLine()

		// Assert
		assert.NotContains(t, got, "\x1b")
		assert.NotContains(t, got, "\r")
		assert.Contains(t, got, "sauron: RUNNING  1 running, 0/2 finished, 1s\n")
	})
}

func TestRunPrinterConcurrent(t *testing.T) {
	// Arrange
	planned := make([]service.Scenario, 20)
	for i := range planned {
		planned[i] = printerScenario(int64(i+1), "s")
	}
	var out lockedBuffer
	p := newRunPrinter(&out, time.Millisecond, &config.SecretMask{})
	p.notify(printerRunStarted(planned...))

	// Act
	var wg sync.WaitGroup
	for _, sc := range planned {
		wg.Go(func() {
			p.notify(scenarioStartedEvent(sc, 0))
			time.Sleep(2 * time.Millisecond)
			p.notify(printerScenarioFinished(sc, service.OutcomePassed, time.Millisecond))
			_ = p.ClosingLine()
		})
	}
	wg.Wait()
	p.notify(service.RunFinishedEvent{At: epoch})
	p.Close()

	// Assert
	assert.Equal(t, 20, strings.Count(out.String(), "PASSED "))
	assert.True(t, strings.HasPrefix(p.ClosingLine(), "sauron: COMPLETE  20 passed, 0 failed  "))
}
