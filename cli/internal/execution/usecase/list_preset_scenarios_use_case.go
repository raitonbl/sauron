package usecase

import (
	"context"

	messages "github.com/cucumber/messages/go/v34"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type PresetScenario struct {
	// The feature file's path inside the project.
	Path string `json:"path"`
	Name string `json:"name"`
	// An outline row's is the row's.
	Line int64 `json:"line"`
}

// Project and Commit are the API's, opened with the ProjectResolver and closed by the use case.
type ListPresetScenariosRequest struct {
	Project, Commit, Preset string
	appusecase.PageRequest
}

type ListPresetScenariosResult = appusecase.Page[PresetScenario]

type listPresetScenariosUseCaseParams struct {
	fx.In
	Parser    service.FeatureParser
	Discovery service.DiscoveryService
	Mask      *config.SecretMask
	// Nil outside the server graphs: only they compose the project module.
	Resolver service.ProjectResolver `optional:"true"`
}

// The scenarios of the project whose nearest preset tag names the preset, by file then line, masked. A preset with
// no file that reads is not found.
func newListPresetScenariosUseCase(in listPresetScenariosUseCaseParams) appusecase.UseCase[ListPresetScenariosRequest, *ListPresetScenariosResult] {
	reader := projectReader{parser: in.Parser, discovery: in.Discovery}
	return appusecase.NewUseCase(func(ctx context.Context, req ListPresetScenariosRequest) (*ListPresetScenariosResult, error) {
		opened, err := openNamedProject(ctx, in.Resolver, req.Project, req.Commit)
		if err != nil {
			return nil, err
		}
		if opened.refusal != nil {
			return nil, appusecase.NotFound("project", req.Project)
		}
		defer func() { _ = opened.source.Close() }()
		if _, ok := opened.source.Presets[req.Preset]; !ok {
			return nil, appusecase.NotFound("preset", req.Preset)
		}
		all := []PresetScenario{}
		reader.eachSelected(ctx, opened.source, nil, func(file string, p *messages.Pickle) {
			if service.PresetOf(p) == req.Preset {
				all = append(all, PresetScenario{Path: in.Mask.Mask(file), Name: in.Mask.Mask(p.Name), Line: model.SourcedPickle{Pickle: p}.Line()})
			}
		})
		return appusecase.NewPage(all, req.PageRequest, ""), nil
	})
}
