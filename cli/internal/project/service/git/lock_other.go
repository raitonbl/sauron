//go:build !darwin && !linux

package git

import "context"

// Off darwin and linux, the release targets, it locks nothing.
func Lock(ctx context.Context, dir string) (unlock func() error, err error) {
	return func() error { return nil }, nil
}
