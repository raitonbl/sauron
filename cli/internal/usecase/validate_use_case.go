package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/delfimarime/sauron/cli/internal/integration"
	"github.com/delfimarime/sauron/cli/internal/service"
)

// validateUseCase checks feature files before anything runs: Gherkin syntax, and each
// step against the catalog: the literal values its types refuse, and the sentences the
// configured engine cannot carry out.
type validateUseCase struct {
	parser    *service.Parser
	discovery service.DiscoveryService
	catalog   integration.Catalog
}

// NewValidateUseCase returns the validate use case: it finds units with discovery, parses their
// feature files with parser and checks each step with catalog. It calls no service.
func NewValidateUseCase(parser *service.Parser, discovery service.DiscoveryService, catalog integration.Catalog) UseCase[ValidateRequest, *ValidateResult] {
	return &validateUseCase{parser: parser, discovery: discovery, catalog: catalog}
}

// Execute fails only when the path cannot be resolved; an invalid feature file is
// reported in the ValidateResult.
func (u *validateUseCase) Execute(ctx context.Context, req ValidateRequest) (*ValidateResult, error) {
	sources, err := u.discovery.Discover(ctx, req.Path)
	if err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	result := &ValidateResult{Features: make([]ValidateFeatureReport, 0, len(sources))}
	for _, src := range sources {
		feature, err := u.parser.Parse(ctx, src)
		if err == nil {
			err = u.checkSteps(feature)
		}
		result.Features = append(result.Features, ValidateFeatureReport{
			Source:    src,
			Scenarios: len(feature.Pickles),
			Err:       err,
		})
	}
	return result, nil
}

// checkSteps reports, at its scenario, each step of feature the catalog refuses.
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
