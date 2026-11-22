package usecase

import (
	"context"
	"errors"
	"fmt"

	"github.com/delfimarime/sauron/cli/internal/engine/language"
	"github.com/delfimarime/sauron/cli/internal/engine/orchestrator"
	"github.com/delfimarime/sauron/cli/internal/integration"
)

// validateUseCase checks feature files before anything runs: Gherkin syntax, and each
// step against the catalog: the literal values its types refuse, and the sentences the
// configured engine cannot carry out.
type validateUseCase struct {
	parser    *language.Parser
	discovery orchestrator.Discovery
	catalog   integration.Catalog
}

// NewValidateUseCase returns the validate use case: it finds units with discovery, parses their
// feature files with parser and checks each step with catalog. It calls no service.
func NewValidateUseCase(parser *language.Parser, discovery orchestrator.Discovery, catalog integration.Catalog) UseCase[ValidateRequest, *ValidateResult] {
	return &validateUseCase{parser: parser, discovery: discovery, catalog: catalog}
}

// Execute fails only when the paths cannot be resolved; an invalid feature file is
// reported in the ValidateResult.
func (u *validateUseCase) Execute(ctx context.Context, req ValidateRequest) (*ValidateResult, error) {
	units, err := u.discovery.Discover(ctx, req.Paths)
	if err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	result := &ValidateResult{Units: make([]ValidateUnitReport, 0, len(units))}
	for _, unit := range units {
		report := ValidateUnitReport{Unit: unit, Features: make([]ValidateFeatureReport, 0, len(unit.Sources))}
		for _, src := range unit.Sources {
			feature, err := u.parser.Parse(ctx, src)
			if err == nil {
				err = u.checkSteps(feature)
			}
			report.Features = append(report.Features, ValidateFeatureReport{
				Source:    src,
				Scenarios: len(feature.Pickles),
				Err:       err,
			})
		}
		result.Units = append(result.Units, report)
	}
	return result, nil
}

// checkSteps reports, at its scenario, each step of feature the catalog refuses.
func (u *validateUseCase) checkSteps(feature language.Feature) error {
	var errs []error
	for _, p := range feature.Pickles {
		sc := language.Scenario{Source: feature.Source, Pickle: p}
		for _, s := range p.Steps {
			if err := u.catalog.Check(s.Text); err != nil {
				errs = append(errs, fmt.Errorf("validate: line %d: scenario %q: %q: %w", sc.Line(), p.Name, s.Text, err))
			}
		}
	}
	return errors.Join(errs...)
}
