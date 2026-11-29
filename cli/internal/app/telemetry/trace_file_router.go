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
// opens at the report's root. A file, and its folder, is made with its first line, so a folder
// with no line has no file. Spans that end before the run's folder opens are held, and written
// to traces.jsonl first; a log line of that time is dropped. A file that cannot be made or a
// write that fails is not returned to the span's processor or the logger, which would print it
// on stderr: the next Open, Close or stop returns it, so it fails the run.
type TraceFileRouter struct {
	mu    sync.Mutex
	dirs  map[string]string
	files map[string]*os.File
	logs  map[string]*os.File
	held  [][]byte
	// writeErr is the first write failure since one was last returned.
	writeErr error
}

func newTraceFileRouter() *TraceFileRouter {
	return &TraceFileRouter{dirs: map[string]string{}, files: map[string]*os.File{}, logs: map[string]*os.File{}}
}

// Open routes traceID's lines to dir, closing the files of its earlier folder.
func (r *TraceFileRouter) Open(traceID, dir string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	errs := []error{r.closeFolder(traceID)}
	r.dirs[traceID] = dir
	if traceID == "" {
		for _, line := range r.held {
			r.writeTo(r.files, tracesFile, "", line)
		}
		r.held = nil
	}
	return errors.Join(append(errs, r.takeWriteErr())...)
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
	delete(r.dirs, traceID)
	delete(r.files, traceID)
	delete(r.logs, traceID)
	return errors.Join(r.closeFile(traces), r.closeFile(logs))
}

func (r *TraceFileRouter) write(traceID string, line []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.routed(traceID)
	if !ok {
		r.held = append(r.held, line)
		return
	}
	r.writeTo(r.files, tracesFile, id, line)
}

func (r *TraceFileRouter) writeLog(traceID string, line []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id, ok := r.routed(traceID); ok {
		r.writeTo(r.logs, logsFileName, id, line)
	}
}

// routed is traceID when its folder is open, else the run's "".
func (r *TraceFileRouter) routed(traceID string) (string, bool) {
	if _, ok := r.dirs[traceID]; ok {
		return traceID, true
	}
	_, ok := r.dirs[""]
	return "", ok
}

// writeTo writes line to the file name of id's folder, making it on its first line.
func (r *TraceFileRouter) writeTo(files map[string]*os.File, name, id string, line []byte) {
	f, ok := files[id]
	if !ok {
		var err error
		if f, err = r.openAppend(r.dirs[id], name); err != nil {
			r.keepWriteErr(err)
			return
		}
		files[id] = f
	}
	r.keepWriteErr(r.writeLine(f, line))
}

// close closes every file, the run's included, and drops the spans held for it.
func (r *TraceFileRouter) close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	clear(r.dirs)
	errs := make([]error, 0, 1+len(r.files)+len(r.logs))
	errs = append(errs, r.takeWriteErr())
	for _, files := range []map[string]*os.File{r.files, r.logs} {
		for _, f := range files {
			errs = append(errs, r.closeFile(f))
		}
		clear(files)
	}
	r.held = nil
	return errors.Join(errs...)
}

// openAppend opens dir's file name for appending, making both.
func (r *TraceFileRouter) openAppend(dir, name string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("telemetry: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("telemetry: %w", err)
	}
	return f, nil
}

func (r *TraceFileRouter) writeLine(f *os.File, line []byte) error {
	if _, err := f.Write(line); err != nil {
		return fmt.Errorf("telemetry: %w", err)
	}
	return nil
}

func (r *TraceFileRouter) closeFile(f *os.File) error {
	if f == nil {
		return nil
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("telemetry: %w", err)
	}
	return nil
}
