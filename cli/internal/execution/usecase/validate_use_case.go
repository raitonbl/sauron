package usecase

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	messages "github.com/cucumber/messages/go/v34"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/integration"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

const (
	validationOK      = "OK"
	validationInvalid = "INVALID"

	problemSyntax          = "SYNTAX"
	problemGroup           = "GROUP"
	problemUndefinedStep   = "UNDEFINED-STEP"
	problemUnsupportedStep = "UNSUPPORTED-STEP"
	problemInvalidValue    = "INVALID-VALUE"
	problemInvalidIndex    = "INVALID-INDEX"
	problemInvalidValues   = "INVALID-VALUES"
)

// A file's path is "[<project>/]<file name>" for Source and "<file name>" for Project.
type ValidateRequest struct {
	// The command line's, already open (cmd closes it).
	Source *service.ProjectSource
	// The API's, opened with the ProjectResolver and closed by the use case.
	Project, Commit string
	// As model.ParseSelection takes them.
	Scenario []string
	// Set by a use case that opened the API's project itself and passes it as Source: paths are as for Project.
	named bool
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
	// Whether the selection runs any of its scenarios; true for the index and the values file, always checked.
	Selected bool `json:"selected"`
	// Each scenario name of the file, once, at its first line: the scope tree of New execution.
	Scenario []ValidateScenario `json:"scenario,omitempty"`
}

type ValidateScenario struct {
	Name string `json:"name"`
	Line int64  `json:"line"`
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
	resolver  service.ProjectResolver
}

type validateUseCaseParams struct {
	fx.In
	Parser    service.FeatureParser
	Discovery service.DiscoveryService
	Catalog   integration.SentenceCatalog
	Mask      *config.SecretMask
	// The server's: the command line validates the Source it opened.
	Resolver service.ProjectResolver `optional:"true"`
}

func newValidateUseCase(in validateUseCaseParams) appusecase.UseCase[ValidateRequest, *ValidateResult] {
	return &validateUseCase{parser: in.Parser, discovery: in.Discovery, catalog: in.Catalog, mask: in.Mask, resolver: in.Resolver}
}

const (
	validateRefused  = "the project cannot be validated"
	defaultIndexFile = "index.yaml"
)

// Fails when the project is refused or a selection entry is (field errors), when its folder cannot be read
// (PATH_NOT_FOUND), or when its clone moved (COMMIT_CHANGED); an invalid file is reported in the result. The index
// and the values file are always checked, a feature file only when the selection runs one of its scenarios: a
// deselected file's problems are listed, but leave the state OK.
// The error's message and each file's path and reasons are masked: they are printed or sent in a response.
func (u *validateUseCase) Execute(ctx context.Context, req ValidateRequest) (*ValidateResult, error) {
	src, named := req.Source, req.named
	if src == nil {
		opened, refusal, err := openNamedProject(ctx, u.resolver, req.Project, req.Commit)
		if err != nil {
			return nil, err
		}
		if refusal != nil {
			return nil, invalidRequest(validateRefused, []appusecase.FieldError{*refusal}, nil)
		}
		defer func() { _ = opened.Close() }()
		src, named = opened, true
	}
	return u.validate(ctx, src, named, req.Scenario)
}

func (u *validateUseCase) validate(ctx context.Context, src *service.ProjectSource, named bool, scenario []string) (*ValidateResult, error) {
	selection, err := model.ParseSelection(scenario)
	if err != nil {
		return nil, u.refusal(scenarioDetails(err))
	}
	sources, err := u.discovery.Discover(ctx, src)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("validate: %w", err)
	}
	if err != nil {
		e := appusecase.Invalid(appusecase.CodePathNotFound, "the path cannot be read", fmt.Errorf("validate: %w", err))
		e.Message = u.mask.Mask(e.Message)
		return nil, e
	}
	// The API's path is the one its file endpoint takes: the file's name inside the project.
	pathOf := func(file string) string {
		if named {
			return file
		}
		return model.FeatureSource{Path: file, Project: src.Name}.DisplayPath()
	}
	result, names := u.features(ctx, src, sources, selection, pathOf)
	if err := selection.Check(names); err != nil {
		return nil, u.refusal(scenarioDetails(err))
	}
	// Whatever the selection: a sentence naming a type nobody defines fails the project as a whole.
	undefined := u.undefinedTypeProblems(src.Project)
	index := cmp.Or(src.IndexFile, defaultIndexFile)
	for _, file := range u.projectFiles(src.Project, len(undefined) > 0) {
		problems := u.projectFileProblems(src.Project, file)
		if file == index {
			problems = append(problems, undefined...)
		}
		f := ValidateFeature{Path: u.mask.Mask(pathOf(file)), Selected: true, Problem: u.reportableProblems(problems)}
		if len(f.Problem) > 0 {
			result.State = validationInvalid
		}
		result.Feature = append(result.Feature, f)
	}
	return result, nil
}

// Each feature file of sources, and each one's scenario names by file name for the selection's check.
func (u *validateUseCase) features(ctx context.Context, src *service.ProjectSource, sources []model.FeatureSource, selection model.Selection, pathOf func(string) string) (*ValidateResult, map[string][]string) {
	result := &ValidateResult{State: validationOK, Feature: make([]ValidateFeature, 0, len(sources))}
	names := map[string][]string{}
	for _, fs := range sources {
		file := filepath.Base(fs.Path)
		// A group error comes with its feature, whose steps are still checked.
		feature, err := u.parser.Parse(ctx, fs)
		f := ValidateFeature{
			Path:              u.mask.Mask(pathOf(file)),
			Name:              feature.Name,
			NumberOfScenarios: len(feature.Pickles),
			Problem:           u.reportableProblems(append(u.parseProblems(err), u.stepProblems(feature)...)),
			Selected:          u.selected(selection, file, feature),
			Scenario:          u.scenariosOf(feature),
		}
		names[file] = make([]string, 0, len(f.Scenario))
		for _, sc := range f.Scenario {
			names[file] = append(names[file], sc.Name)
		}
		if f.Selected && len(f.Problem) > 0 {
			result.State = validationInvalid
		}
		result.Feature = append(result.Feature, f)
	}
	return result, names
}

// Its reasons masked: an entry may quote a secret.
func (u *validateUseCase) refusal(details []appusecase.FieldError) error {
	for i := range details {
		details[i].Reason = u.mask.Mask(details[i].Reason)
	}
	return invalidRequest(validateRefused, details, nil)
}

// A file that holds no scenario, as one that cannot be parsed, is selected when the selection names it.
func (u *validateUseCase) selected(s model.Selection, file string, feature model.FeatureFile) bool {
	if len(feature.Pickles) == 0 {
		return s.SelectsFile(file)
	}
	return slices.ContainsFunc(feature.Pickles, func(p *messages.Pickle) bool { return s.Selects(file, p.Name) })
}

func (u *validateUseCase) scenariosOf(feature model.FeatureFile) []ValidateScenario {
	var out []ValidateScenario
	for _, p := range feature.Pickles {
		if !slices.ContainsFunc(out, func(s ValidateScenario) bool { return s.Name == p.Name }) {
			out = append(out, ValidateScenario{Name: p.Name, Line: model.SourcedPickle{Pickle: p}.Line()})
		}
	}
	return out
}

// The index (index.yaml when there is none and withIndex), the values file and every other file the project's reading
// found a problem in, sorted.
func (u *validateUseCase) projectFiles(p model.Project, withIndex bool) []string {
	candidates := []string{p.IndexFile, p.ValuesFile}
	if withIndex {
		candidates = append(candidates, cmp.Or(p.IndexFile, defaultIndexFile))
	}
	var files []string
	for _, file := range append(candidates, slices.Collect(maps.Keys(p.Problems))...) {
		if file != "" && !slices.Contains(files, file) {
			files = append(files, file)
		}
	}
	slices.Sort(files)
	return files
}

// The problems project's reading found in file, and for the values file each value its parameter's schema refuses.
func (u *validateUseCase) projectFileProblems(p model.Project, file string) []ValidateProblem {
	values := file == p.ValuesFile || strings.HasPrefix(file, "values.")
	var problems []ValidateProblem
	for _, e := range joinedErrors(p.Problems[file]) {
		problem := ValidateProblem{Type: problemInvalidIndex, Reason: e.Error()}
		switch _, syntax := errors.AsType[*config.SyntaxError](e); {
		case syntax:
			problem.Type = problemSyntax
		case values:
			problem.Type = problemInvalidValues
		}
		problems = append(problems, problem)
	}
	if file != p.ValuesFile {
		return problems
	}
	for _, name := range slices.Sorted(maps.Keys(p.Values)) {
		param, ok := p.Parameters[name]
		if !ok {
			continue
		}
		if err := runtime.CheckValue(param.Type, p.Values[name]); err != nil {
			problems = append(problems, ValidateProblem{Type: problemInvalidValues, Reason: fmt.Sprintf("parameter %q: %v", name, err)})
		}
	}
	return problems
}

// One problem of the index per plugin sentence naming a type neither the project's index nor the configuration
// defines, in the catalog's order.
func (u *validateUseCase) undefinedTypeProblems(p model.Project) []ValidateProblem {
	var problems []ValidateProblem
	for _, t := range u.catalog.UndefinedTypes(p.Types) {
		problems = append(problems, ValidateProblem{
			Type:   problemInvalidIndex,
			Reason: fmt.Sprintf("sentence %q names {%s}, a type neither the project nor the configuration defines", t.Sentence, t.Type),
		})
	}
	return problems
}

func (u *validateUseCase) parseProblems(err error) []ValidateProblem {
	errs := joinedErrors(err)
	problems := make([]ValidateProblem, 0, len(errs))
	for _, e := range errs {
		p := ValidateProblem{Type: problemSyntax, Reason: e.Error()}
		if errors.Is(e, service.ErrGroupTag) {
			p.Type = problemGroup
		}
		if le, ok := errors.AsType[*model.LineError](e); ok {
			p.Line = le.Line
		}
		problems = append(problems, p)
	}
	return problems
}

func (u *validateUseCase) stepProblems(feature model.FeatureFile) []ValidateProblem {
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
