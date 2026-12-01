package usecase

import (
	"cmp"
	"context"
	"slices"

	messages "github.com/cucumber/messages/go/v34"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/service"
)

type CollectionParameter struct {
	Name              string `json:"name"`
	NumberOfScenarios int    `json:"numberOfScenarios"`
}

type ListCollectionParametersRequest struct {
	Collection string
	PageRequest
}

type ListCollectionParametersResult = Page[CollectionParameter]

type listCollectionParametersUseCase struct {
	parser    service.FeatureParser
	discovery service.DiscoveryService
	cfg       config.Configuration
}

func newListCollectionParametersUseCase(parser service.FeatureParser, discovery service.DiscoveryService, cfg config.Configuration) UseCase[ListCollectionParametersRequest, *ListCollectionParametersResult] {
	return &listCollectionParametersUseCase{parser: parser, discovery: discovery, cfg: cfg}
}

// The parameters the collection's scenarios refer to, by name, after their outlines are expanded. A file or a template
// that cannot be read is skipped: validation reports it.
func (u *listCollectionParametersUseCase) Execute(ctx context.Context, req ListCollectionParametersRequest) (*ListCollectionParametersResult, error) {
	root, path, err := openCollection(u.cfg.Web.WorkDirectory, req.Collection)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	sources, _ := u.discovery.Discover(ctx, root, path)
	scenarios := map[string]int{}
	for _, src := range sources {
		feature, _ := u.parser.Parse(ctx, src)
		for _, p := range feature.Pickles {
			for name := range u.namesOf(p) {
				scenarios[name]++
			}
		}
	}
	all := make([]CollectionParameter, 0, len(scenarios))
	for name, n := range scenarios {
		all = append(all, CollectionParameter{Name: name, NumberOfScenarios: n})
	}
	slices.SortFunc(all, func(a, b CollectionParameter) int { return cmp.Compare(a.Name, b.Name) })
	return newPage(all, req.PageRequest, ""), nil
}

func (u *listCollectionParametersUseCase) namesOf(p *messages.Pickle) map[string]bool {
	names := map[string]bool{}
	for _, s := range p.Steps {
		for _, text := range u.textsOf(s) {
			found, _ := runtime.ParameterNames(text)
			for _, name := range found {
				names[name] = true
			}
		}
	}
	return names
}

func (u *listCollectionParametersUseCase) textsOf(s *messages.PickleStep) []string {
	texts := []string{s.Text}
	if s.Argument == nil {
		return texts
	}
	if d := s.Argument.DocString; d != nil {
		texts = append(texts, d.Content)
	}
	if t := s.Argument.DataTable; t != nil {
		for _, row := range t.Rows {
			for _, cell := range row.Cells {
				texts = append(texts, cell.Value)
			}
		}
	}
	return texts
}
