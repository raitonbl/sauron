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

// openScenario starts the root span of a new trace, as a scenario does, and opens that
// trace's files in root's folder dir.
func openScenario(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root, name, dir string) (ctxSpan func(string), end func(), traceID string) {
	t.Helper()
	ctx, span := tracer.Start(t.Context(), name)
	traceID = span.SpanContext().TraceID().String()
	require.NoError(t, router.Open(traceID, filepath.Join(root, dir)))
	return func(child string) {
		_, s := tracer.Start(ctx, child)
		s.End()
	}, func() { span.End() }, traceID
}

func endSpan(t *testing.T, tracer trace.Tracer, name string) {
	_, span := tracer.Start(t.Context(), name)
	span.End()
}

func TestTraceFileRouter(t *testing.T) {
	tests := []struct {
		name string
		act  func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error
		// want is the spans' names of each folder's traces.jsonl, by folder under root.
		want    map[string][]string
		wantErr error
		wantMsg string
	}{
		{
			name: "a span of an opened trace lands in its folder's file, made if absent",
			act: func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				child, end, _ := openScenario(t, tracer, router, root, "scenario", "deploy/Deploys-on-tag")
				child("step")
				end()
				return nil
			},
			want: map[string][]string{"deploy/Deploys-on-tag": {"step", "scenario"}, ".": nil},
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
				child, end, traceID := openScenario(t, tracer, router, root, "scenario", "s1")
				child("step")
				require.NoError(t, router.Close(traceID))
				child("late")
				end()
				return nil
			},
			want: map[string][]string{"s1": {"step"}},
		},
		{
			name: "two traces open at once write their own files",
			act: func(t *testing.T, tracer trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				childA, endA, _ := openScenario(t, tracer, router, root, "a", "s1")
				childB, endB, _ := openScenario(t, tracer, router, root, "b", "s2")
				childB("b step")
				childA("a step")
				endA()
				endB()
				return nil
			},
			want: map[string][]string{"s1": {"a step", "a"}, "s2": {"b step", "b"}, ".": nil},
		},
		{
			name: "a folder that cannot be made fails the open",
			act: func(t *testing.T, _ trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, os.WriteFile(filepath.Join(root, "blocked"), []byte("a file"), 0o600))
				return router.Open(scenarioTraceID, filepath.Join(root, "blocked", "s1"))
			},
			wantErr: syscall.ENOTDIR, wantMsg: "telemetry",
		},
		{
			name: "a traces.jsonl that cannot be opened fails the open",
			act: func(t *testing.T, _ trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, os.MkdirAll(filepath.Join(root, "s1", tracesFile), 0o755))
				return router.Open(scenarioTraceID, filepath.Join(root, "s1"))
			},
			wantErr: syscall.EISDIR, wantMsg: "telemetry",
		},
		{
			name: "a span that cannot be written fails the next close, not its write",
			act: func(t *testing.T, _ trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				require.NoError(t, router.Open(scenarioTraceID, filepath.Join(root, "s1")))
				require.NoError(t, router.files[""].Close())
				router.write(otherTraceID, []byte("{}\n"))
				return router.Close(scenarioTraceID)
			},
			wantErr: os.ErrClosed, wantMsg: "telemetry: write",
		},
		{
			name: "a log line that cannot be written fails the next open, not its write",
			act: func(t *testing.T, _ trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				require.NoError(t, router.logs[""].Close())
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
				require.NoError(t, router.logs[scenarioTraceID].Close())
				router.writeLog(scenarioTraceID, []byte("{}\n"))
				router.logs[scenarioTraceID] = nil
				require.Error(t, router.Close(scenarioTraceID))
				return router.Close("")
			},
		},
		{
			name: "a write failure not yet reported fails the stop",
			act: func(t *testing.T, _ trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open("", root))
				logs := router.logs[""]
				require.NoError(t, logs.Close())
				router.writeLog(otherTraceID, []byte("{}\n"))
				router.logs[""] = nil
				return router.close()
			},
			wantErr: os.ErrClosed, wantMsg: "telemetry: write",
		},
		{
			name: "a file that cannot be closed fails the close",
			act: func(t *testing.T, _ trace.Tracer, router *TraceFileRouter, root string) error {
				require.NoError(t, router.Open(scenarioTraceID, filepath.Join(root, "s1")))
				require.NoError(t, router.files[scenarioTraceID].Close())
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
				assert.Equal(t, want, namesIn(t, filepath.Join(root, dir)), dir)
			}
		})
	}
}
