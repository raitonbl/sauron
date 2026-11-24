package cmd

import (
	"fmt"
	"io"
	"sync"

	"github.com/delfimarime/sauron/cli/internal/service"
)

const (
	progressAuto   = "auto"
	progressLive   = "live"
	progressAppend = "append"
	progressNone   = "none"
)

type progressTableRenderer interface {
	draw(t *progressTable)
	Close() error
}

// progressTableMonitor folds a run's events into a table and draws it after each one. The run
// delivers the events one at a time.
type progressTableMonitor struct {
	table    *progressTable
	renderer progressTableRenderer
	once     sync.Once
	err      error
}

// newProgressTableMonitor is nil for --progress none: no monitor is passed. Until the live
// renderer exists, live and auto draw as append.
func newProgressTableMonitor(mode string, stderr io.Writer) (*progressTableMonitor, error) {
	switch mode {
	case progressNone:
		return nil, nil
	case progressAuto, progressLive, progressAppend:
		return &progressTableMonitor{table: newProgressTable(), renderer: newAppendingTableRenderer(stderr)}, nil
	default:
		return nil, fmt.Errorf("--progress %q is not %s, %s, %s or %s", mode, progressAuto, progressLive, progressAppend, progressNone)
	}
}

func (m *progressTableMonitor) Notify(e service.Event) {
	m.table.apply(e)
	m.renderer.draw(m.table)
	if _, ok := e.(service.RunFinished); ok {
		_ = m.Close()
	}
}

// Close ends the drawing, once: the run's end does it, so nothing is drawn after the final
// table is printed. It is safe on a nil monitor.
func (m *progressTableMonitor) Close() error {
	if m == nil {
		return nil
	}
	m.once.Do(func() { m.err = m.renderer.Close() })
	return m.err
}
