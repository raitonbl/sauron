package builtin

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func (t *toolkit) FileShouldHaveChecksum(_ context.Context, file string, alg service.Algorithm, digest string) error {
	return t.onFile(file, func(p string) error { return t.hasher.Verify(p, alg, digest) })
}

func (t *toolkit) FileShouldMatchChecksumFile(ctx context.Context, file string, sums service.FileRef) error {
	return t.onFile(file, t.checksumFileCheck(ctx, sums))
}

func (t *toolkit) ChecksumIsSaved(ctx context.Context, alg service.Algorithm, file, key string) (context.Context, error) {
	return ctx, t.onFile(file, func(p string) error {
		sum, err := t.hasher.Sum(p, alg)
		if err != nil {
			return err
		}
		return t.values.Set(key, sum)
	})
}

// The checksum file is read after the checked file.
func (t *toolkit) checksumFileCheck(ctx context.Context, sums service.FileRef) func(path string) error {
	return func(p string) error {
		s, err := t.resolveFileRef(ctx, sums)
		if err != nil {
			return err
		}
		return t.hasher.VerifyAgainstChecksumFile(p, s)
	}
}
