package telemetry

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const (
	tracesFile   = "traces.jsonl"
	logsFileName = "logs.jsonl"
)

// TraceFileRouter writes each span to the traces.jsonl, and each log line to the logs.jsonl,
// of its trace's folder while that trace is open, and else to the run's, which the trace id ""
// opens at the report's root. Spans that end before the run's files open are held, and written
// to traces.jsonl first; a log line of that time is dropped. A write that fails is not returned
// to the span's processor or the logger, which would print it on stderr: the next Open, Close or
// stop returns it, so it fails the run.
type TraceFileRouter struct {
	mu    sync.Mutex
	files map[string]*os.File
	logs  map[string]*os.File
	held  [][]byte
	// writeErr is the first write failure since one was last returned.
	writeErr error
}

func newTraceFileRouter() *TraceFileRouter {
	return &TraceFileRouter{files: map[string]*os.File{}, logs: map[string]*os.File{}}
}

// Open makes dir, with its parents, and its traces.jsonl and logs.jsonl. An open trace's earlier files are closed.
func (r *TraceFileRouter) Open(traceID, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("telemetry: %w", err)
	}
	traces, err := openAppend(filepath.Join(dir, tracesFile))
	if err != nil {
		return err
	}
	logs, err := openAppend(filepath.Join(dir, logsFileName))
	if err != nil {
		return errors.Join(err, closeFile(traces))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	errs := []error{r.takeWriteErr(), r.closeFolder(traceID)}
	r.files[traceID], r.logs[traceID] = traces, logs
	if traceID == "" {
		for _, line := range r.held {
			errs = append(errs, writeLine(traces, line))
		}
		r.held = nil
	}
	return errors.Join(errs...)
}

// Close closes traceID's files; its later spans and log lines go to the run's.
func (r *TraceFileRouter) Close(traceID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return errors.Join(r.takeWriteErr(), r.closeFolder(traceID))
}

func (r *TraceFileRouter) takeWriteErr() error {
	err := r.writeErr
	r.writeErr = nil
	return err
}

func (r *TraceFileRouter) keepWriteErr(err error) {
	if r.writeErr == nil {
		r.writeErr = err
	}
}

func (r *TraceFileRouter) closeFolder(traceID string) error {
	traces, logs := r.files[traceID], r.logs[traceID]
	delete(r.files, traceID)
	delete(r.logs, traceID)
	return errors.Join(closeFile(traces), closeFile(logs))
}

func (r *TraceFileRouter) write(traceID string, line []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := routed(r.files, traceID)
	if !ok {
		r.held = append(r.held, line)
		return
	}
	r.keepWriteErr(writeLine(f, line))
}

func (r *TraceFileRouter) writeLog(traceID string, line []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if f, ok := routed(r.logs, traceID); ok {
		r.keepWriteErr(writeLine(f, line))
	}
}

// routed is traceID's file, else the run's.
func routed(files map[string]*os.File, traceID string) (*os.File, bool) {
	if f, ok := files[traceID]; ok {
		return f, true
	}
	f, ok := files[""]
	return f, ok
}

// close closes every file, the run's included, and drops the spans held for it.
func (r *TraceFileRouter) close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	errs := make([]error, 0, 1+len(r.files)+len(r.logs))
	errs = append(errs, r.takeWriteErr())
	for _, files := range []map[string]*os.File{r.files, r.logs} {
		for _, f := range files {
			errs = append(errs, closeFile(f))
		}
		clear(files)
	}
	r.held = nil
	return errors.Join(errs...)
}

func openAppend(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("telemetry: %w", err)
	}
	return f, nil
}

func writeLine(f *os.File, line []byte) error {
	if _, err := f.Write(line); err != nil {
		return fmt.Errorf("telemetry: %w", err)
	}
	return nil
}

func closeFile(f *os.File) error {
	if f == nil {
		return nil
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("telemetry: %w", err)
	}
	return nil
}
