package telemetry

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
)

const scenarioTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"

type scenarioSpan struct {
	traceID string
	// Starts and ends a span under the scenario's.
	child func(name string)
	end   func()
}

func openScenario(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root, name, dir string) scenarioSpan {
	t.Helper()
	ctx, span := tracer.Start(t.Context(), name)
	traceID := span.SpanContext().TraceID().String()
	require.NoError(t, router.Open(traceID, filepath.Join(root, dir)))
	return scenarioSpan{
		traceID: traceID,
		child: func(child string) {
			_, s := tracer.Start(ctx, child)
			s.End()
		},
		end: func() { span.End() },
	}
}

func endSpan(t *testing.T, tracer trace.Tracer, name string) {
	_, span := tracer.Start(t.Context(), name)
	span.End()
}

func TestTraceFileRouter(t *testing.T) {
	tests := []struct {
		name string
		act  func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error
		// The spans' names of each folder's traces.jsonl, by folder under root.
		want       map[string][]string
		wantAbsent []string
		wantErr    error
		wantMsg    string
	}{
		{
			name: "a span of an opened trace lands in its folder's file, made if absent",
			act: func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				scenario := openScenario(t, tracer, router, root, "scenario", "deploy/Deploys-on-tag")
				scenario.child("step")
				scenario.end()
				return nil
			},
			want:       map[string][]string{"deploy/Deploys-on-tag": {"step", "scenario"}},
			wantAbsent: []string{tracesFileName},
		},
		{
			name: "a span of no opened trace lands in the run's file",
			act: func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				endSpan(t, tracer, "run")
				return nil
			},
			want: map[string][]string{".": {"run"}},
		},
		{
			name: "spans ended before the run's files open are held, then written first",
			act: func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error {
				endSpan(t, tracer, "plugin start")
				endSpan(t, tracer, "configure")
				require.NoError(t, router.Open("", root))
				endSpan(t, tracer, "run")
				return nil
			},
			want: map[string][]string{".": {"plugin start", "configure", "run"}},
		},
		{
			name: "a closed trace's file keeps what it holds and takes no more",
			act: func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				scenario := openScenario(t, tracer, router, root, "scenario", "s1")
				scenario.child("step")
				require.NoError(t, router.Close(scenario.traceID))
				scenario.child("late")
				scenario.end()
				return nil
			},
			want: map[string][]string{"s1": {"step"}},
		},
		{
			name: "two traces open at once write their own files",
			act: func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				scenarioA := openScenario(t, tracer, router, root, "a", "s1")
				scenarioB := openScenario(t, tracer, router, root, "b", "s2")
				scenarioB.child("b step")
				scenarioA.child("a step")
				scenarioA.end()
				scenarioB.end()
				return nil
			},
			want: map[string][]string{"s1": {"a step", "a"}, "s2": {"b step", "b"}, ".": nil},
		},
		{
			name: "nothing written leaves no file",
			act: func(t *testing.T, _ trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				require.NoError(t, router.Open(scenarioTraceID, filepath.Join(root, "s1")))
				require.NoError(t, router.Close(scenarioTraceID))
				return router.closeAll()
			},
			wantAbsent: []string{tracesFileName, logsFileName, filepath.Join("s1", tracesFileName), filepath.Join("s1", logsFileName)},
		},
		{
			name: "a file appears with its first line",
			act: func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				scenario := openScenario(t, tracer, router, root, "scenario", "s1")
				scenario.end()
				return nil
			},
			want:       map[string][]string{"s1": {"scenario"}},
			wantAbsent: []string{tracesFileName, logsFileName, filepath.Join("s1", logsFileName)},
		},
		{
			name: "spans held before the run are written at Open",
			act: func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error {
				endSpan(t, tracer, "plugin start")
				return router.Open("", root)
			},
			want: map[string][]string{".": {"plugin start"}},
		},
		{
			name: "a file that cannot be created fails the run",
			act: func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, os.WriteFile(filepath.Join(root, "blocked"), []byte("a file"), 0o600))
				require.NoError(t, router.Open("", root))
				scenario := openScenario(t, tracer, router, root, "scenario", "blocked")
				scenario.end()
				err := router.Close(scenario.traceID)
				require.NoError(t, router.Close(scenario.traceID))
				return err
			},
			wantErr: syscall.ENOTDIR, wantMsg: "telemetry: ",
		},
		{
			name: "a trace opened twice writes to its latest folder",
			act: func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error {
				scenario := openScenario(t, tracer, router, root, "scenario", "s1")
				scenario.child("first")
				require.NoError(t, router.Open(scenario.traceID, filepath.Join(root, "s2")))
				scenario.child("second")
				scenario.end()
				return nil
			},
			want: map[string][]string{"s1": {"first"}, "s2": {"second", "scenario"}},
		},
		{
			name: "after Close a trace's lines go to the run's",
			act: func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				scenario := openScenario(t, tracer, router, root, "scenario", "s1")
				scenario.child("step")
				require.NoError(t, router.Close(scenario.traceID))
				scenario.end()
				return nil
			},
			want: map[string][]string{"s1": {"step"}, ".": {"scenario"}},
		},
		{
			name: "a span that cannot be written fails the next close, not its write",
			act: func(t *testing.T, _ trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				require.NoError(t, router.Open(scenarioTraceID, filepath.Join(root, "s1")))
				router.writeSpan(otherTraceID, []byte("{}\n"))
				require.NoError(t, router.traceFiles[""].Close())
				router.writeSpan(otherTraceID, []byte("{}\n"))
				return router.Close(scenarioTraceID)
			},
			wantErr: os.ErrClosed, wantMsg: "telemetry: write",
		},
		{
			name: "a log line that cannot be written fails the next open, not its write",
			act: func(t *testing.T, _ trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				router.writeLog(otherTraceID, []byte("{}\n"))
				require.NoError(t, router.logFiles[""].Close())
				router.writeLog(otherTraceID, []byte("{}\n"))
				return router.Open(scenarioTraceID, filepath.Join(root, "s1"))
			},
			wantErr: os.ErrClosed, wantMsg: "telemetry: write",
		},
		{
			name: "a write failure is reported once",
			act: func(t *testing.T, _ trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				require.NoError(t, router.Open(scenarioTraceID, filepath.Join(root, "s1")))
				router.writeLog(scenarioTraceID, []byte("{}\n"))
				require.NoError(t, router.logFiles[scenarioTraceID].Close())
				router.writeLog(scenarioTraceID, []byte("{}\n"))
				router.logFiles[scenarioTraceID] = nil
				require.Error(t, router.Close(scenarioTraceID))
				return router.Close("")
			},
		},
		{
			name: "a write failure not yet reported fails the stop",
			act: func(t *testing.T, _ trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				router.writeLog(otherTraceID, []byte("{}\n"))
				require.NoError(t, router.logFiles[""].Close())
				router.writeLog(otherTraceID, []byte("{}\n"))
				router.logFiles[""] = nil
				return router.closeAll()
			},
			wantErr: os.ErrClosed, wantMsg: "telemetry: write",
		},
		{
			name: "a file that cannot be closed fails the close",
			act: func(t *testing.T, _ trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open(scenarioTraceID, filepath.Join(root, "s1")))
				router.writeSpan(scenarioTraceID, []byte("{}\n"))
				require.NoError(t, router.traceFiles[scenarioTraceID].Close())
				return router.Close(scenarioTraceID)
			},
			wantErr: os.ErrClosed, wantMsg: "telemetry",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := t.TempDir()
			router := newTraceFileRouter()
			tracer, _ := newFileTracer(t, router)

			// Act
			err := tt.act(t, tracer, router, root)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			for dir, want := range tt.want {
				assert.Equal(t, want, spanNamesIn(t, filepath.Join(root, dir)), dir)
			}
			for _, path := range tt.wantAbsent {
				assert.NoFileExists(t, filepath.Join(root, path))
			}
		})
	}
}
