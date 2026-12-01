package usecase

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	problemInvalidParams   = "INVALID-PARAMETERS"
)

// Path is the command line's; Collection, a name inside the web app's work directory, is the API's.
// A feature's path is "[<collection>/]<file name>" for Path and "<file name>" for Collection.
type ValidateRequest struct {
	Path       string
	Collection string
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
	catalog   integration.SentenceCatalog
	mask      *config.SecretMask
	cfg       config.Configuration
}

func newValidateUseCase(parser service.FeatureParser, discovery service.DiscoveryService, catalog integration.SentenceCatalog, mask *config.SecretMask, cfg config.Configuration) UseCase[ValidateRequest, *ValidateResult] {
	return &validateUseCase{parser: parser, discovery: discovery, catalog: catalog, mask: mask, cfg: cfg}
}

const validateRefused = "the collection cannot be validated"

// Fails only when the path cannot be resolved (PATH_NOT_FOUND) or the collection is refused (a field error);
// an invalid feature file is reported in the result.
// The error's message and each file's path and reasons are masked: they are printed or sent in a response.
func (u *validateUseCase) Execute(ctx context.Context, req ValidateRequest) (*ValidateResult, error) {
	var root *os.Root
	if req.Collection != "" {
		var refusal *FieldError
		root, req.Path, refusal = resolveCollection(u.cfg.Web.WorkDirectory, req.Collection)
		if refusal != nil {
			return nil, invalidRequest(validateRefused, []FieldError{*refusal}, nil)
		}
		defer func() { _ = root.Close() }()
	}
	sources, err := u.discovery.Discover(ctx, root, req.Path)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("validate: %w", err)
	}
	if err != nil {
		e := invalid(CodePathNotFound, "the path cannot be read", fmt.Errorf("validate: %w", err))
		e.Message = u.mask.Mask(e.Message)
		return nil, e
	}
	result := &ValidateResult{State: validationOK, Feature: make([]ValidateFeature, 0, len(sources))}
	// The API's path is the one its file endpoint takes: the file's name inside the collection.
	pathOf := service.FeatureSource.DisplayPath
	if req.Collection != "" {
		pathOf = func(src service.FeatureSource) string { return filepath.Base(src.Path) }
	}
	for _, src := range sources {
		// A group error comes with its feature, whose steps are still checked.
		feature, err := u.parser.Parse(ctx, src)
		problems := append(u.parseProblems(err), u.stepProblems(feature)...)
		f := ValidateFeature{
			Path:              u.mask.Mask(pathOf(src)),
			Name:              feature.Name,
			NumberOfScenarios: len(feature.Pickles),
			Problem:           u.reportableProblems(problems),
		}
		if len(f.Problem) > 0 {
			result.State = validationInvalid
		}
		result.Feature = append(result.Feature, f)
	}
	if f := u.parametersFile(root, req, sources, pathOf); f != nil {
		if len(f.Problem) > 0 {
			result.State = validationInvalid
		}
		result.Feature = append(result.Feature, *f)
	}
	return result, nil
}

// The collection's parameters file as a file of the result, nil when it has none; a feature file's run reads none.
func (u *validateUseCase) parametersFile(root *os.Root, req ValidateRequest, sources []service.FeatureSource, pathOf func(service.FeatureSource) string) *ValidateFeature {
	if len(sources) == 0 || sources[0].Collection == "" {
		return nil
	}
	dir, err := openCollectionDir(root, req.Collection, req.Path)
	if err != nil {
		// Discovery has just read it: nothing is left to report.
		return nil
	}
	defer func() { _ = dir.Close() }()
	params, err := readParameters(dir, u.cfg.Types)
	if params.File == "" {
		return nil
	}
	return &ValidateFeature{
		Path:    u.mask.Mask(pathOf(service.FeatureSource{Path: filepath.Join(req.Path, params.File), Collection: sources[0].Collection})),
		Problem: u.reportableProblems(u.parametersProblems(err)),
	}
}

func (u *validateUseCase) parametersProblems(err error) []ValidateProblem {
	if err == nil {
		return nil
	}
	errs := []error{err}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		errs = joined.Unwrap()
	}
	problems := make([]ValidateProblem, 0, len(errs))
	for _, e := range errs {
		p := ValidateProblem{Type: problemInvalidParams, Reason: e.Error()}
		if _, ok := errors.AsType[*config.SyntaxError](e); ok {
			p.Type = problemSyntax
		}
		problems = append(problems, p)
	}
	return problems
}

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
		if errors.Is(e, service.ErrGroupTag) {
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

// Reasons are masked, an outline's rows are reported once, and the order is line, then type.
func (u *validateUseCase) reportableProblems(problems []ValidateProblem) []ValidateProblem {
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
