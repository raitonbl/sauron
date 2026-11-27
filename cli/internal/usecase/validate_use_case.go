package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration"
	"github.com/delfimarime/sauron/cli/internal/service"
)

type ValidateRequest struct {
	Path string
}

type ValidateResult struct {
	Features []ValidateFeatureReport
}

func (u *ValidateResult) Valid() bool {
	for _, f := range u.Features {
		if f.Err != nil {
			return false
		}
	}
	return true
}

type ValidateFeatureReport struct {
	Source    service.Source
	Scenarios int
	Err       error
}

type validateUseCase struct {
	parser    service.FeatureParser
	discovery service.DiscoveryService
	catalog   integration.Catalog
	mask      *config.SecretMask
}

func NewValidateUseCase(parser service.FeatureParser, discovery service.DiscoveryService, catalog integration.Catalog, mask *config.SecretMask) UseCase[ValidateRequest, *ValidateResult] {
	return &validateUseCase{parser: parser, discovery: discovery, catalog: catalog, mask: mask}
}

// Execute fails only when the path cannot be resolved; an invalid feature file is
// reported in the ValidateResult. Each file's path and error are masked, since the
// command prints them.
func (u *validateUseCase) Execute(ctx context.Context, req ValidateRequest) (*ValidateResult, error) {
	sources, err := u.discovery.Discover(ctx, req.Path)
	if err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	result := &ValidateResult{Features: make([]ValidateFeatureReport, 0, len(sources))}
	for _, src := range sources {
		// A group error comes with its feature, whose steps are still checked.
		feature, err := u.parser.Parse(ctx, src)
		err = errors.Join(err, u.checkSteps(feature))
		src.Path = u.mask.Mask(src.Path)
		result.Features = append(result.Features, ValidateFeatureReport{
			Source:    src,
			Scenarios: len(feature.Pickles),
			Err:       u.mask.MaskError(err),
		})
	}
	return result, nil
}

func (u *validateUseCase) checkSteps(feature service.Feature) error {
	var errs []error
	for _, p := range feature.Pickles {
		sc := service.Scenario{Source: feature.Source, Pickle: p}
		for _, s := range p.Steps {
			if err := u.catalog.Check(s.Text); err != nil {
				errs = append(errs, fmt.Errorf("validate: line %d: scenario %q: %q: %w", sc.Line(), p.Name, s.Text, err))
			}
		}
	}
	return errors.Join(errs...)
}
