package usecase

import (
	"cmp"
	"context"
	"slices"

	"github.com/raitonbl/sauron/cli/internal/integration/plugin"
)

type Plugin struct {
	ID          string  `json:"id"` // the alias
	Name        string  `json:"name,omitempty"`
	Description string  `json:"description,omitempty"`
	Version     string  `json:"version,omitempty"`
	Setting     []Entry `json:"setting,omitempty"`
}

type ListPluginsRequest struct {
	Offset int
	Limit  int
}

type ListPluginsResult = Page[Plugin]

type listPluginsUseCase struct {
	descriptors plugin.Descriptors
}

func NewListPluginsUseCase(descriptors plugin.Descriptors) UseCase[ListPluginsRequest, *ListPluginsResult] {
	return &listPluginsUseCase{descriptors: descriptors}
}

func (u *listPluginsUseCase) Execute(_ context.Context, req ListPluginsRequest) (*ListPluginsResult, error) {
	descriptors := u.descriptors()
	all := make([]Plugin, 0, len(descriptors))
	for _, d := range descriptors {
		p := Plugin{ID: d.Alias, Name: d.Name, Description: d.Description, Version: d.Version}
		for _, s := range d.Settings {
			p.Setting = append(p.Setting, newEntry(s.Key, s.Value, s.Sensitive))
		}
		slices.SortFunc(p.Setting, func(a, b Entry) int { return cmp.Compare(a.Key, b.Key) })
		all = append(all, p)
	}
	slices.SortFunc(all, func(a, b Plugin) int { return cmp.Compare(a.ID, b.ID) })
	return &ListPluginsResult{Items: paginate(all, req.Offset, req.Limit), Total: len(all)}, nil
}
