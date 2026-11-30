package telemetry

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const (
	tracesFileName = "traces.jsonl"
	logsFileName   = "logs.jsonl"
)

// Appends each span and each log line to the traces.jsonl and logs.jsonl of its trace's folder
// while that trace is open, else of the run's, which the trace id "" opens. A file and its folder
// are made with their first line. Spans that end before the run's folder opens are held; a log line
// of that time is dropped. A failed write is returned by the next Open, Close or stop, so it fails
// the run instead of being printed by the logger. A trace's progress lines go to the report
// OnProgress gave it, until the trace closes.
type TraceFileRouter struct {
	// Apart from mu, so a report that waits on its reader never holds up the log files.
	progressMu      sync.RWMutex
	progress        map[string]func(message string, attempt int)
	mu              sync.Mutex
	dirs            map[string]string
	traceFiles      map[string]*os.File
	logFiles        map[string]*os.File
	heldSpanLines   [][]byte
	pendingWriteErr error
}

func newTraceFileRouter() *TraceFileRouter {
	return &TraceFileRouter{
		progress: map[string]func(string, int){}, dirs: map[string]string{}, traceFiles: map[string]*os.File{}, logFiles: map[string]*os.File{},
	}
}

// Routes traceID's lines to dir, closing the files of its earlier folder.
func (r *TraceFileRouter) Open(traceID, dir string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	errs := []error{r.closeFolder(traceID)}
	r.dirs[traceID] = dir
	if traceID == "" {
		for _, line := range r.heldSpanLines {
			r.writeTo(r.traceFiles, tracesFileName, "", line)
		}
		r.heldSpanLines = nil
	}
	return errors.Join(append(errs, r.takeWriteErr())...)
}

func (r *TraceFileRouter) OnProgress(traceID string, report func(message string, attempt int)) {
	r.progressMu.Lock()
	defer r.progressMu.Unlock()
	r.progress[traceID] = report
}

func (r *TraceFileRouter) reportProgress(traceID, message string, attempt int) {
	r.progressMu.RLock()
	defer r.progressMu.RUnlock()
	if report, ok := r.progress[traceID]; ok {
		report(message, attempt)
	}
}

// Closes traceID's files; its later spans and log lines go to the run's, and its progress nowhere.
// It returns once no report of traceID's is running.
func (r *TraceFileRouter) Close(traceID string) error {
	r.progressMu.Lock()
	delete(r.progress, traceID)
	r.progressMu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	return errors.Join(r.takeWriteErr(), r.closeFolder(traceID))
}

func (r *TraceFileRouter) takeWriteErr() error {
	err := r.pendingWriteErr
	r.pendingWriteErr = nil
	return err
}

func (r *TraceFileRouter) keepWriteErr(err error) {
	if r.pendingWriteErr == nil {
		r.pendingWriteErr = err
	}
}

func (r *TraceFileRouter) closeFolder(traceID string) error {
	traces, logs := r.traceFiles[traceID], r.logFiles[traceID]
	delete(r.dirs, traceID)
	delete(r.traceFiles, traceID)
	delete(r.logFiles, traceID)
	return errors.Join(r.closeFile(traces), r.closeFile(logs))
}

func (r *TraceFileRouter) writeSpan(traceID string, line []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.openFolderID(traceID)
	if !ok {
		r.heldSpanLines = append(r.heldSpanLines, line)
		return
	}
	r.writeTo(r.traceFiles, tracesFileName, id, line)
}

func (r *TraceFileRouter) writeLog(traceID string, line []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id, ok := r.openFolderID(traceID); ok {
		r.writeTo(r.logFiles, logsFileName, id, line)
	}
}

// Falls back to the run's folder, ""; false when that is not open either.
func (r *TraceFileRouter) openFolderID(traceID string) (string, bool) {
	if _, ok := r.dirs[traceID]; ok {
		return traceID, true
	}
	_, ok := r.dirs[""]
	return "", ok
}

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

func (r *TraceFileRouter) closeAll() error {
	r.progressMu.Lock()
	clear(r.progress)
	r.progressMu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	clear(r.dirs)
	errs := make([]error, 0, 1+len(r.traceFiles)+len(r.logFiles))
	errs = append(errs, r.takeWriteErr())
	for _, files := range []map[string]*os.File{r.traceFiles, r.logFiles} {
		for _, f := range files {
			errs = append(errs, r.closeFile(f))
		}
		clear(files)
	}
	r.heldSpanLines = nil
	return errors.Join(errs...)
}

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
