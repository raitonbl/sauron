package usecase

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

type Collection struct {
	Name string `json:"name"`
}

type ListCollectionsRequest struct {
	PageRequest
}

type ListCollectionsResult = Page[Collection]

// The work directory's direct subdirectories, by name; hidden ones are left out.
func newListCollectionsUseCase(cfg config.Configuration) UseCase[ListCollectionsRequest, *ListCollectionsResult] {
	return newUseCase(func(_ context.Context, req ListCollectionsRequest) (*ListCollectionsResult, error) {
		entries, err := os.ReadDir(cfg.Web.WorkDirectory)
		if err != nil {
			return nil, fmt.Errorf("list collections: %w", err)
		}
		all := make([]Collection, 0, len(entries))
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				all = append(all, Collection{Name: e.Name()})
			}
		}
		return newPage(all, req.PageRequest, ""), nil
	})
}
