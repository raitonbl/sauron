package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

// Times only the purge of one deleted execution; the folder is built and deleted with the timer stopped.
func BenchmarkStorePurge(b *testing.B) {
	// A 500-scenario report, then the same with a checkout.
	for _, n := range []int{2500, 10000} {
		b.Run(fmt.Sprintf("files=%d", n), func(b *testing.B) {
			s := New(b.TempDir())
			for b.Loop() {
				b.StopTimer()
				r := testRecord("alpha", "01J", model.ExecutionStateComplete)
				dir, err := s.Make("alpha", "01J")
				require.NoError(b, err)
				require.NoError(b, s.Save(r))
				for i := range n {
					folder := filepath.Join(dir, "report", fmt.Sprintf("s%05d", i/5))
					require.NoError(b, os.MkdirAll(folder, 0o755))
					require.NoError(b, os.WriteFile(filepath.Join(folder, fmt.Sprintf("f%d.txt", i%5)), []byte("scenario"), 0o600))
				}
				require.NoError(b, s.Delete("alpha", "01J"))
				b.StartTimer()
				err = s.Purge()
				b.StopTimer()
				require.NoError(b, err)
				b.StartTimer()
			}
		})
	}
}
