package usecase

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
)

type Collection struct {
	Name             string `json:"name"`
	NumberOfFeatures int    `json:"numberOfFeatures"`
}

type ListCollectionsRequest struct {
	PageRequest
}

type ListCollectionsResult = Page[Collection]

// The work directory's direct subdirectories, by name; hidden ones are left out. Each counts the feature files a run
// of it would find, read through the work directory's root and not parsed; one discovery refuses counts 0.
func newListCollectionsUseCase(discovery service.DiscoveryService, cfg config.Configuration) UseCase[ListCollectionsRequest, *ListCollectionsResult] {
	return newUseCase(func(ctx context.Context, req ListCollectionsRequest) (*ListCollectionsResult, error) {
		root, err := os.OpenRoot(cfg.Web.WorkDirectory)
		if err != nil {
			return nil, fmt.Errorf("list collections: %w", err)
		}
		defer func() { _ = root.Close() }()
		entries, err := fs.ReadDir(root.FS(), ".")
		if err != nil {
			return nil, fmt.Errorf("list collections: %w", err)
		}
		all := make([]Collection, 0, len(entries))
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				sources, _ := discovery.Discover(ctx, root, filepath.Join(cfg.Web.WorkDirectory, e.Name()))
				all = append(all, Collection{Name: e.Name(), NumberOfFeatures: len(sources)})
			}
		}
		return newPage(all, req.PageRequest, ""), nil
	})
}
