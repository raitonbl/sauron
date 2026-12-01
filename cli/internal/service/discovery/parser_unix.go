//go:build unix

package discovery

import (
	"fmt"
	"os"
	"syscall"
)

// A named pipe opened non-blocking would fail its reads while its writer has not written yet.
func readBlocking(f *os.File) error {
	if err := syscall.SetNonblock(int(f.Fd()), false); err != nil {
		return fmt.Errorf("set blocking: %w", err)
	}
	return nil
}
