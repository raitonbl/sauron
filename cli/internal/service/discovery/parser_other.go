//go:build !unix

package discovery

import "os"

// Elsewhere there is no named pipe to read.
func readBlocking(*os.File) error {
	return nil
}
