package cmd

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// draining is the heartbeat's word while the run drains: the run has no state of that name.
const draining = "DRAINING"

// runPrinter is the run's subscriber for the terminal: one plain line per event that
// matters, and a heartbeat after refresh of silence. Writes are best effort.
type runPrinter struct {
	mu      sync.Mutex
	w       io.Writer
	state   service.RunState
	mask    *config.SecretMask
	refresh time.Duration
	timer   *time.Timer
	// began is taken at RunStartedEvent, ended at RunFinishedEvent; lastLine is the last write.
	began, ended, lastLine time.Time
	// stopped is set by RunFinishedEvent or Close: no line and no heartbeat after it.
	stopped, closed bool
}

func newRunPrinter(w io.Writer, refresh time.Duration, mask *config.SecretMask) *runPrinter {
	return &runPrinter{w: w, refresh: refresh, mask: mask}
}

// Consume prints every event until events closes. Run it on a goroutine of its own (Bus.Attach).
func (p *runPrinter) Consume(events <-chan event.Envelope[service.Event]) {
	for env := range events {
		p.notify(env.Event)
	}
}

func (p *runPrinter) notify(e service.Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	change := p.state.Apply(e)
	switch e := e.(type) {
	case service.RunStartedEvent:
		if !change.Execution {
			return
		}
		p.began = time.Now()
		p.writeLine(fmt.Sprintf("sauron: %s  %s in %s", service.StateRunning,
			p.plural(p.state.Count.Total(), "scenario"), p.plural(len(e.Features), "feature")))
		p.timer = time.AfterFunc(p.refresh, p.beat)
	case service.ScenarioFinishedEvent:
		if !change.ScenarioState {
			return
		}
		r := e.Result
		var name string
		if r.Scenario.Pickle != nil {
			name = r.Scenario.Name
		}
		p.writeLine(fmt.Sprintf("%-9s  %s  %s  %d/%d  %s", r.Outcome, name, r.Scenario.Location(),
			p.finishedCount(), p.state.Count.Total(), p.formatElapsed(r.Duration)))
	case service.RunDrainingEvent:
		if change.Execution {
			p.writeLine(p.progress(draining))
		}
	case service.RunCancellingEvent:
		if change.Execution {
			p.writeLine(p.progress(string(service.StateCancelling)))
		}
	case service.RunFinishedEvent:
		if change.Execution {
			p.ended = time.Now()
			p.stop()
		}
	}
}

// Closing is "" before RunStartedEvent.
func (p *runPrinter) Closing() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.began.IsZero() {
		return ""
	}
	c := p.state.Count
	var b strings.Builder
	fmt.Fprintf(&b, "sauron: %s  %d passed, %d failed", p.state.State, c.Passed, c.Failed)
	for _, n := range []struct {
		count int
		word  string
	}{{c.Errored, "errored"}, {c.Skipped, "skipped"}, {c.Cancelled, "cancelled"}} {
		if n.count > 0 {
			fmt.Fprintf(&b, ", %d %s", n.count, n.word)
		}
	}
	end := p.ended
	if end.IsZero() {
		end = time.Now()
	}
	fmt.Fprintf(&b, "  %s", p.formatElapsed(end.Sub(p.began)))
	return b.String()
}

func (p *runPrinter) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	p.stop()
}

func (p *runPrinter) beat() {
	p.mu.Lock()
	defer p.mu.Unlock()
	// A line written while this callback waited for the lock has re-armed the timer already.
	if p.stopped || time.Since(p.lastLine) < p.refresh {
		return
	}
	word := string(service.StateWaiting)
	switch {
	case p.state.State == service.StateCancelling:
		word = string(service.StateCancelling)
	case p.state.Draining():
		word = draining
	case p.state.Count.Running > 0:
		word = string(service.StateRunning)
	}
	p.writeLine(p.progress(word))
}

func (p *runPrinter) progress(word string) string {
	return fmt.Sprintf("sauron: %s  %d running, %d/%d finished, %s", word, p.state.Count.Running,
		p.finishedCount(), p.state.Count.Total(), p.formatElapsed(time.Since(p.began)))
}

func (p *runPrinter) finishedCount() int {
	c := p.state.Count
	return c.Total() - c.Waiting - c.Running
}

// writeLine must be called with mu held; it restarts the heartbeat.
func (p *runPrinter) writeLine(line string) {
	if p.stopped {
		return
	}
	_, _ = io.WriteString(p.w, p.mask.Mask(line)+"\n")
	p.lastLine = time.Now()
	if p.timer != nil {
		p.timer.Reset(p.refresh)
	}
}

func (p *runPrinter) stop() {
	p.stopped = true
	if p.timer != nil {
		p.timer.Stop()
	}
}

// formatElapsed rounds to 100 ms under a minute, to the second above.
func (p *runPrinter) formatElapsed(d time.Duration) string {
	if d < time.Minute {
		return d.Round(100 * time.Millisecond).String()
	}
	return d.Round(time.Second).String()
}

func (p *runPrinter) plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}
