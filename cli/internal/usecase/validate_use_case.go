package usecase

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration"
	"github.com/raitonbl/sauron/cli/internal/service"
)

const (
	validationOK      = "OK"
	validationInvalid = "INVALID"

	problemSyntax          = "SYNTAX"
	problemGroup           = "GROUP"
	problemUndefinedStep   = "UNDEFINED-STEP"
	problemUnsupportedStep = "UNSUPPORTED-STEP"
	problemInvalidValue    = "INVALID-VALUE"
)

type ValidateRequest struct {
	Path string
}

type ValidateResult struct {
	State   string            `json:"state"`
	Feature []ValidateFeature `json:"feature,omitempty"`
}

func (r *ValidateResult) Valid() bool {
	return r.State == validationOK
}

type ValidateFeature struct {
	Path              string            `json:"path"`
	Name              string            `json:"name,omitempty"`
	NumberOfScenarios int               `json:"numberOfScenarios"`
	Problem           []ValidateProblem `json:"problem,omitempty"`
}

type ValidateProblem struct {
	Type   string `json:"type"`
	Line   int64  `json:"line,omitzero"`
	Reason string `json:"reason"`
}

type validateUseCase struct {
	parser    service.FeatureParser
	discovery service.DiscoveryService
	catalog   integration.Catalog
	mask      *config.SecretMask
}

func newValidateUseCase(parser service.FeatureParser, discovery service.DiscoveryService, catalog integration.Catalog, mask *config.SecretMask) UseCase[ValidateRequest, *ValidateResult] {
	return &validateUseCase{parser: parser, discovery: discovery, catalog: catalog, mask: mask}
}

// Execute fails only when the path cannot be resolved, with a PATH_NOT_FOUND Error; an invalid feature file is
// reported in the ValidateResult. The error's message and each file's path and reasons are masked, since
// they are printed or sent in a response.
func (u *validateUseCase) Execute(ctx context.Context, req ValidateRequest) (*ValidateResult, error) {
	sources, err := u.discovery.Discover(ctx, req.Path)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("validate: %w", err)
	}
	if err != nil {
		e := invalid(CodePathNotFound, "the path cannot be read", fmt.Errorf("validate: %w", err))
		e.Message = u.mask.Mask(e.Message)
		return nil, e
	}
	result := &ValidateResult{State: validationOK, Feature: make([]ValidateFeature, 0, len(sources))}
	for _, src := range sources {
		// A group error comes with its feature, whose steps are still checked.
		feature, err := u.parser.Parse(ctx, src)
		problems := append(u.parseProblems(err), u.stepProblems(feature)...)
		f := ValidateFeature{
			Path:              u.mask.Mask(src.RelativePath()),
			Name:              feature.Name,
			NumberOfScenarios: len(feature.Pickles),
			Problem:           u.distinct(problems),
		}
		if len(f.Problem) > 0 {
			result.State = validationInvalid
		}
		result.Feature = append(result.Feature, f)
	}
	return result, nil
}

// parseProblems is one problem per error the parser joined.
func (u *validateUseCase) parseProblems(err error) []ValidateProblem {
	if err == nil {
		return nil
	}
	errs := []error{err}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		errs = joined.Unwrap()
	}
	problems := make([]ValidateProblem, 0, len(errs))
	for _, e := range errs {
		p := ValidateProblem{Type: problemSyntax, Reason: e.Error()}
		if errors.Is(e, service.ErrGroup) {
			p.Type = problemGroup
		}
		if le, ok := errors.AsType[*service.LineError](e); ok {
			p.Line = le.Line
		}
		problems = append(problems, p)
	}
	return problems
}

func (u *validateUseCase) stepProblems(feature service.FeatureFile) []ValidateProblem {
	var problems []ValidateProblem
	for _, p := range feature.Pickles {
		for _, s := range p.Steps {
			err := u.catalog.Check(s.Text)
			if err == nil {
				continue
			}
			problem := ValidateProblem{Type: problemInvalidValue, Line: feature.LineOf(s), Reason: err.Error()}
			switch {
			case errors.Is(err, integration.ErrUndefinedStep):
				problem.Type, problem.Reason = problemUndefinedStep, fmt.Sprintf("no sentence matches %q", s.Text)
			case errors.Is(err, integration.ErrNotGitEngine), errors.Is(err, integration.ErrNoMergeRequestStart):
				problem.Type = problemUnsupportedStep
			}
			problems = append(problems, problem)
		}
	}
	return problems
}

// distinct masks the reasons, reports an outline's rows once and sorts by line, then type.
func (u *validateUseCase) distinct(problems []ValidateProblem) []ValidateProblem {
	var out []ValidateProblem
	for _, p := range problems {
		p.Reason = u.mask.Mask(p.Reason)
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b ValidateProblem) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Type, b.Type))
	})
	return out
}
