package builtin

import (
	"context"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

func (t *toolkit) FileShouldHaveChecksum(_ context.Context, file string, alg service.Algorithm, digest string) error {
	return t.onFile(file, func(p string) error { return t.hasher.Verify(p, alg, digest) })
}

func (t *toolkit) FileShouldMatchChecksumFile(ctx context.Context, file string, sums service.FileRef) error {
	return t.onFile(file, t.againstSums(ctx, sums))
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

// againstSums checks a file against the checksum file sums, which is read after the file.
func (t *toolkit) againstSums(ctx context.Context, sums service.FileRef) func(path string) error {
	return func(p string) error {
		s, err := t.ref(ctx, sums)
		if err != nil {
			return err
		}
		return t.hasher.VerifyFile(p, s)
	}
}
