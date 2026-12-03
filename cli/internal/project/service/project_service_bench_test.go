package service

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

// Local projects, each with an index and five feature files.
func BenchmarkProjectServiceList(b *testing.B) {
	for _, n := range []int{50, 200} {
		b.Run(fmt.Sprintf("projects=%d", n), func(b *testing.B) {
			home := b.TempDir()
			for p := range n {
				dir := filepath.Join(home, "projects", fmt.Sprintf("p%03d", p))
				require.NoError(b, os.MkdirAll(dir, 0o750))
				require.NoError(b, os.WriteFile(filepath.Join(dir, "index.yaml"), []byte("name: x\n"), 0o600))
				for f := range 5 {
					require.NoError(b, os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%d.feature", f)), []byte("Feature: f\n"), 0o600))
				}
			}
			s := newProjectService(config.Configuration{Home: home}, nil, nil, zap.NewNop())
			s.decode = testDecoder()
			for b.Loop() {
				all, err := s.List(b.Context())
				require.NoError(b, err)
				require.Len(b, all, n)
			}
		})
	}
}
