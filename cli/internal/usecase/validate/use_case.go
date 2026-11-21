// Package validate is the use case that checks feature files before anything runs:
// Gherkin syntax today; the closed vocabulary and the order of dynamic values once the
// language layer has them.
package validate

import (
	"context"
	"fmt"

	"github.com/spf13/afero"
	"go.opentelemetry.io/otel/trace"

	"github.com/delfimarime/hecate/cli/internal/engine/language"
	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	"github.com/delfimarime/hecate/cli/internal/usecase"
)

type useCase struct {
	fs        afero.Fs
	discovery orchestrator.Discovery
	tp        trace.TracerProvider
}

// NewUseCase returns the validate use case: it finds units with discovery and parses
// their feature files from fs, without calling any service.
func NewUseCase(fs afero.Fs, discovery orchestrator.Discovery, tp trace.TracerProvider) usecase.UseCase[Request, *Result] {
	return &useCase{fs: fs, discovery: discovery, tp: tp}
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
			feature, err := language.Parse(ctx, u.tp, u.fs, src)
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
