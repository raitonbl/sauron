// Package validate is the use case that checks feature files before anything runs:
// Gherkin syntax, the literal values of plugins' custom placeholders, and the Git-only
// sentences when the engine is not the repository's own CI; the closed vocabulary and
// the order of dynamic values once the language layer has them.
package validate

import (
	"context"
	"errors"
	"fmt"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/engine/language"
	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	"github.com/delfimarime/hecate/cli/internal/integration"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
	"github.com/delfimarime/hecate/cli/internal/usecase"
)

type useCase struct {
	parser    *language.Parser
	discovery orchestrator.Discovery
	plugins   plugin.Registry
	// notGit is set when the configuration selects an engine that is not the
	// repository's own CI; with none selected, the Git-only sentences are not checked.
	notGit bool
}

// NewUseCase returns the validate use case: it finds units with discovery, parses their
// feature files with parser and checks each step's custom values with plugins, the
// started plugins' sentences. It calls no service.
func NewUseCase(parser *language.Parser, discovery orchestrator.Discovery, cfg config.Configuration, plugins plugin.Registry) usecase.UseCase[Request, *Result] {
	e, ok := cfg.Engine()
	return &useCase{parser: parser, discovery: discovery, plugins: plugins, notGit: ok && !e.IsRepository()}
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
			if err == nil {
				err = u.checkSteps(feature)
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

// checkSteps reports, at its scenario, each step of feature with a custom value a
// plugin's type refuses, and, when notGit, each step only the repository's own CI
// carries out.
func (u *useCase) checkSteps(feature language.Feature) error {
	var errs []error
	for _, p := range feature.Pickles {
		sc := language.Scenario{Source: feature.Source, Pickle: p}
		for _, s := range p.Steps {
			err := u.plugins.Check(s.Text)
			if err == nil && u.notGit && integration.GitOnly(s.Text) {
				err = integration.ErrNotGitEngine
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("validate: line %d: scenario %q: %q: %w", sc.Line(), p.Name, s.Text, err))
			}
		}
	}
	return errors.Join(errs...)
}
