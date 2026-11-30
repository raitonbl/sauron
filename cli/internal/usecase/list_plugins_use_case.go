package usecase

import (
	"cmp"
	"context"
	"slices"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type Plugin struct {
	ID          string         `json:"id"` // the alias
	Name        string         `json:"name,omitempty"`
	Description string         `json:"description,omitempty"`
	Version     string         `json:"version,omitempty"`
	Kind        string         `json:"kind,omitempty"`
	Setting     []SettingEntry `json:"setting,omitempty"`
}

type ListPluginsRequest struct {
	PageRequest
}

type ListPluginsResult = Page[Plugin]

func newListPluginsUseCase(plugins service.PluginService) UseCase[ListPluginsRequest, *ListPluginsResult] {
	return newUseCase(func(_ context.Context, req ListPluginsRequest) (*ListPluginsResult, error) {
		descriptors := plugins.List()
		all := make([]Plugin, 0, len(descriptors))
		for _, d := range descriptors {
			p := Plugin{ID: d.Alias, Name: d.Name, Description: d.Description, Version: d.Version, Kind: d.Kind}
			for _, s := range d.Settings {
				p.Setting = append(p.Setting, newSettingEntry(s.Key, s.Value, s.Sensitive))
			}
			slices.SortFunc(p.Setting, func(a, b SettingEntry) int { return cmp.Compare(a.Key, b.Key) })
			all = append(all, p)
		}
		slices.SortFunc(all, func(a, b Plugin) int { return cmp.Compare(a.ID, b.ID) })
		return newPage(all, req.PageRequest, ""), nil
	})
}
