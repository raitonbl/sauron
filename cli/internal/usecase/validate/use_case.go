// Package validate is the use case that checks feature files before anything runs:
// Gherkin syntax, and the Git-only sentences when the engine is not the repository's
// own CI; the closed vocabulary and the order of dynamic values once the language layer
// has them.
package validate

import (
	"context"
	"errors"
	"fmt"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/engine/language"
	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	"github.com/delfimarime/hecate/cli/internal/integration"
	"github.com/delfimarime/hecate/cli/internal/usecase"
)

type useCase struct {
	parser    *language.Parser
	discovery orchestrator.Discovery
	// notGit is set when the configuration selects an engine that is not the
	// repository's own CI; with none selected, the Git-only sentences are not checked.
	notGit bool
}

// NewUseCase returns the validate use case: it finds units with discovery and parses
// their feature files with parser, without calling any service.
func NewUseCase(parser *language.Parser, discovery orchestrator.Discovery, cfg config.Configuration) usecase.UseCase[Request, *Result] {
	e, ok := cfg.Engine()
	return &useCase{parser: parser, discovery: discovery, notGit: ok && !e.IsRepository()}
}

// Execute fails only when the paths cannot be resolved; an invalid feature file is
// reported in the Result.
func (u *useCase) Execute(ctx context.Context, req Request) (*Result, error) {
	units, err := u.discovery.Discover(ctx, req.Paths)
	if err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	result := &Result{Units: make([]UnitReport, 0, len(units))}
	for _, unit := range units {
		report := UnitReport{Unit: unit, Features: make([]FeatureReport, 0, len(unit.Sources))}
		for _, src := range unit.Sources {
			feature, err := u.parser.Parse(ctx, src)
			if err == nil && u.notGit {
				err = gitOnlySteps(feature)
			}
			report.Features = append(report.Features, FeatureReport{
				Source:    src,
				Scenarios: len(feature.Pickles),
				Err:       err,
			})
		}
		result.Units = append(result.Units, report)
	}
	return result, nil
}

// gitOnlySteps reports each step of feature that only the repository's own CI carries
// out, at its scenario.
func gitOnlySteps(feature language.Feature) error {
	var errs []error
	for _, p := range feature.Pickles {
		sc := language.Scenario{Source: feature.Source, Pickle: p}
		for _, s := range p.Steps {
			if integration.GitOnly(s.Text) {
				errs = append(errs, fmt.Errorf("validate: line %d: scenario %q: %q: %w", sc.Line(), p.Name, s.Text, integration.ErrNotGitEngine))
			}
		}
	}
	return errors.Join(errs...)
}
