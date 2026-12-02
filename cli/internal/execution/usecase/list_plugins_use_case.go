package usecase

import (
	"cmp"
	"context"
	"slices"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type Plugin struct {
	ID          string                    `json:"id"` // the alias
	Name        string                    `json:"name,omitempty"`
	Description string                    `json:"description,omitempty"`
	Version     string                    `json:"version,omitempty"`
	Kind        string                    `json:"kind,omitempty"`
	Setting     []appusecase.SettingEntry `json:"setting,omitempty"`
}

type ListPluginsRequest struct {
	appusecase.PageRequest
}

type ListPluginsResult = appusecase.Page[Plugin]

func newListPluginsUseCase(plugins service.PluginService) appusecase.UseCase[ListPluginsRequest, *ListPluginsResult] {
	return appusecase.NewUseCase(func(_ context.Context, req ListPluginsRequest) (*ListPluginsResult, error) {
		descriptors := plugins.List()
		all := make([]Plugin, 0, len(descriptors))
		for _, d := range descriptors {
			p := Plugin{ID: d.Alias, Name: d.Name, Description: d.Description, Version: d.Version, Kind: d.Kind}
			for _, s := range d.Settings {
				p.Setting = append(p.Setting, appusecase.NewSettingEntry(s.Key, s.Value, s.Sensitive))
			}
			slices.SortFunc(p.Setting, func(a, b appusecase.SettingEntry) int { return cmp.Compare(a.Key, b.Key) })
			all = append(all, p)
		}
		slices.SortFunc(all, func(a, b Plugin) int { return cmp.Compare(a.ID, b.ID) })
		return appusecase.NewPage(all, req.PageRequest, ""), nil
	})
}
