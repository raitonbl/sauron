package scheduler

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service/store"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// Times only what Remove holds the scheduler's lock for; the folder is built and purged with the timer stopped.
func BenchmarkSchedulerRemoveUnderLock(b *testing.B) {
	// A 500-scenario report, then the same with a checkout.
	for _, n := range []int{2500, 10000} {
		b.Run(fmt.Sprintf("files=%d", n), func(b *testing.B) {
			dir := b.TempDir()
			s := &scheduler{
				executions: map[string]*execution{},
				encode:     func(c model.ExecutionChange) model.APIEvent { return model.APIEvent{ExecutionID: c.Execution.ID} },
				apiEvents:  event.New[model.APIEvent](event.WithReplay(replaySize)),
				store:      store.New(dir),
			}
			for b.Loop() {
				b.StopTimer()
				e, _ := newTestExecution(b)
				e.snapshot.Project, e.snapshot.State = testProject, model.ExecutionStateComplete
				writeExecutionFolder(b, s.store, n)
				s.executions[e.snapshot.ID] = e
				b.StartTimer()
				s.mu.Lock()
				err := s.removeLocked(e)
				s.mu.Unlock()
				b.StopTimer()
				require.NoError(b, err)
				// Frees the folder Remove moves aside, so the next iteration's has its name; BenchmarkStorePurge times it.
				require.NoError(b, s.store.Purge())
				b.StartTimer()
			}
		})
	}
}

func BenchmarkSchedulerSubscribe(b *testing.B) {
	s := &scheduler{apiEvents: event.New[model.APIEvent](event.WithReplay(replaySize))}
	b.ReportAllocs()
	for b.Loop() {
		s.Subscribe("", nil).Close()
	}
}

// files files of one execution's folder, five to a scenario folder.
func writeExecutionFolder(b *testing.B, st *store.Store, files int) {
	b.Helper()
	dir, err := st.Make(testProject, testExecutionID)
	require.NoError(b, err)
	for i := range files {
		folder := filepath.Join(dir, "report", fmt.Sprintf("s%05d", i/5))
		require.NoError(b, os.MkdirAll(folder, 0o755))
		require.NoError(b, os.WriteFile(filepath.Join(folder, fmt.Sprintf("f%d.txt", i%5)), []byte("scenario"), 0o600))
	}
}
