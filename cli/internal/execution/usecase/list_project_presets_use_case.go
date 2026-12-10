package usecase

import (
	"context"
	"maps"
	"slices"

	messages "github.com/cucumber/messages/go/v34"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type ProjectPreset struct {
	Name string `json:"name"`
	File string `json:"file"`
	// The tag a scenario names it with.
	Tag string `json:"tag"`
	// The selected scenarios whose nearest preset tag names it.
	NumberOfScenarios int `json:"numberOfScenarios"`
	// By name.
	Parameters []PresetParameter `json:"parameters"`
}

type PresetParameter struct {
	Name string `json:"name"`
	// As the preset file holds it.
	Value string `json:"value"`
	// What a scenario of the preset reads.
	ResolvedValue string `json:"resolvedValue"`
}

// Project and Commit are the API's, opened with the ProjectResolver and closed by the use case.
type ListProjectPresetsRequest struct {
	Project, Commit string
	// Only these scenarios are counted; as model.ParseSelection takes them.
	Scenario []string
	appusecase.PageRequest
}

type ListProjectPresetsResult struct {
	appusecase.Page[ProjectPreset]
	// The selected scenarios, each outline row counted: the ones no preset counts read the shared values.
	NumberOfScenarios int
}

type listProjectPresetsUseCaseParams struct {
	fx.In
	Parser    service.FeatureParser
	Discovery service.DiscoveryService
	Mask      *config.SecretMask
	Cfg       config.Configuration
	// Nil outside the server graphs: only they compose the project module.
	Resolver service.ProjectResolver `optional:"true"`
}

const listPresetsRefused = "the presets cannot be listed"

// The project's presets that read without a problem, by name, their values masked; validation reports the others.
func newListProjectPresetsUseCase(in listProjectPresetsUseCaseParams) appusecase.UseCase[ListProjectPresetsRequest, *ListProjectPresetsResult] {
	reader := projectReader{parser: in.Parser, discovery: in.Discovery}
	return appusecase.NewUseCase(func(ctx context.Context, req ListProjectPresetsRequest) (*ListProjectPresetsResult, error) {
		opened, err := openNamedProject(ctx, in.Resolver, req.Project, req.Commit)
		if err != nil {
			return nil, err
		}
		if opened.refusal != nil {
			return nil, appusecase.NotFound("project", req.Project)
		}
		defer func() { _ = opened.source.Close() }()
		selection, err := model.ParseSelection(req.Scenario)
		if err != nil {
			return nil, invalidRequest(listPresetsRefused, scenarioDetails(err), nil)
		}
		scenarios, total := map[string]int{}, 0
		reader.eachSelected(ctx, opened.source, selection, func(_ string, p *messages.Pickle) {
			scenarios[service.PresetOf(p)]++
			total++
		})
		opened.source.FillPresets(ctx, runtime.NewPresetResolver(in.Cfg))
		presets := opened.source.Presets
		all := make([]ProjectPreset, 0, len(presets))
		for _, name := range slices.Sorted(maps.Keys(presets)) {
			all = append(all, presetOf(name, presets[name], scenarios[name], in.Mask))
		}
		return &ListProjectPresetsResult{Page: *appusecase.NewPage(all, req.PageRequest, ""), NumberOfScenarios: total}, nil
	})
}

// An unfilled preset shows its values as both.
func presetOf(name string, preset model.Preset, scenarios int, mask *config.SecretMask) ProjectPreset {
	out := ProjectPreset{Name: name, File: preset.File, Tag: service.PresetTagPrefix + name, NumberOfScenarios: scenarios, Parameters: []PresetParameter{}}
	raw := preset.Raw
	if raw == nil {
		raw = preset.Values
	}
	for _, param := range slices.Sorted(maps.Keys(preset.Values)) {
		out.Parameters = append(out.Parameters, PresetParameter{Name: param, Value: mask.Mask(raw[param]), ResolvedValue: mask.Mask(preset.Values[param])})
	}
	return out
}
