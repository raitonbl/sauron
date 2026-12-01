//go:build unix

package discovery

import (
	"fmt"
	"os"
	"syscall"
)

// readBlocking puts a named pipe, which read opens with O_NONBLOCK so a pipe with no writer
// cannot hang the open, back into blocking mode: non-blocking reads would fail with EAGAIN
// until the writer writes, while blocking ones wait for it as a regular read would.
func readBlocking(f *os.File) error {
	if err := syscall.SetNonblock(int(f.Fd()), false); err != nil {
		return fmt.Errorf("set blocking: %w", err)
	}
	return nil
}
