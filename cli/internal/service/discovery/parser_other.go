//go:build !unix

package discovery

import "os"

// readBlocking does nothing off unix: os.ModeNamedPipe is never reported for a file there
// (Windows pipes live under \\.\pipe\, not in a collection), and O_NONBLOCK has no effect on
// an open, so the file already reads in blocking mode.
func readBlocking(*os.File) error {
	return nil
}
