package usecase

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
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
	problemPreset          = "PRESET"
	problemInvalidPreset   = "INVALID-PRESET"
)

// A file's path is "[<project>/]<file name>" for Source and "<file name>" for Project.
type ValidateRequest struct {
	// The command line's, already open (cmd closes it).
	Source *service.ProjectSource
	// The API's, opened with the ProjectResolver and closed by the use case.
	Project, Commit string
	// As model.ParseSelection takes them.
	Scenario []string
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
	// Fills the presets' values.
	cfg config.Configuration
}

type validateUseCaseParams struct {
	fx.In
	Parser    service.FeatureParser
	Discovery service.DiscoveryService
	Catalog   integration.SentenceCatalog
	Mask      *config.SecretMask
	Cfg       config.Configuration
	// The server's: the command line validates the Source it opened.
	Resolver service.ProjectResolver `optional:"true"`
}

func newValidateUseCase(in validateUseCaseParams) appusecase.UseCase[ValidateRequest, *ValidateResult] {
	return &validateUseCase{parser: in.Parser, discovery: in.Discovery, catalog: in.Catalog, mask: in.Mask, resolver: in.Resolver, cfg: in.Cfg}
}

const validateRefused = "the project cannot be validated"

// What a project's check found: its result, or the refusal that kept it from being checked, never both.
type validation struct {
	result *ValidateResult
	// Masked: a field error "scenario" per refused selection entry, or the "project" PATH_NOT_FOUND of unreadable.
	refusal []appusecase.FieldError
	// Why the project's folder cannot be read.
	unreadable error
}

// Fails when the project is refused or a selection entry is (field errors), when its folder cannot be read
// (PATH_NOT_FOUND), or when its clone moved (COMMIT_CHANGED); an invalid file is reported in the result. The index
// and the values file are always checked, a feature file only when the selection runs one of its scenarios: a
// deselected file's problems are listed, but leave the state OK.
// The error's message and each file's path and reasons are masked: they are printed or sent in a response.
func (u *validateUseCase) Execute(ctx context.Context, req ValidateRequest) (*ValidateResult, error) {
	src, named := req.Source, false
	if src == nil {
		opened, err := openNamedProject(ctx, u.resolver, req.Project, req.Commit)
		if err != nil {
			return nil, err
		}
		if opened.refusal != nil {
			return nil, invalidRequest(validateRefused, []appusecase.FieldError{*opened.refusal}, nil)
		}
		defer func() { _ = opened.source.Close() }()
		src, named = opened.source, true
	}
	v, err := u.check(ctx, src, named, req.Scenario)
	switch {
	case err != nil:
		return nil, err
	case v.unreadable != nil:
		e := appusecase.Invalid(appusecase.CodePathNotFound, "the path cannot be read", v.unreadable)
		e.Message = u.mask.Mask(e.Message)
		return nil, e
	case v.refusal != nil:
		return nil, invalidRequest(validateRefused, v.refusal, nil)
	}
	return v.result, nil
}

// Paths are as for ValidateRequest.Project when named, else as for Source. Fails only when ctx ends. It fills src's
// presets, which its caller then reads filled.
func (u *validateUseCase) check(ctx context.Context, src *service.ProjectSource, named bool, scenario []string) (validation, error) {
	selection, err := model.ParseSelection(scenario)
	if err != nil {
		return validation{refusal: u.masked(scenarioDetails(err))}, nil
	}
	src.FillPresets(ctx, runtime.NewPresetResolver(u.cfg))
	sources, err := u.discovery.Discover(ctx, src)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return validation{}, fmt.Errorf("validate: %w", err)
	}
	if err != nil {
		err = fmt.Errorf("validate: %w", err)
		return validation{unreadable: err, refusal: []appusecase.FieldError{{Field: "project", Code: appusecase.CodePathNotFound, Reason: u.mask.Mask(err.Error())}}}, nil
	}
	// The API's path is the one its file endpoint takes: the file's path inside the project.
	pathOf := func(file string) string {
		if named || src.Name == "" {
			return file
		}
		return src.Name + "/" + file
	}
	result, names := u.features(ctx, sources, selection, src.Project, pathOf)
	if err := selection.Check(names); err != nil {
		return validation{refusal: u.masked(scenarioDetails(err))}, nil
	}
	for _, file := range u.projectFiles(src.Project) {
		f := ValidateFeature{Path: u.mask.Mask(pathOf(file)), Selected: true, Problem: u.reportableProblems(u.projectFileProblems(src.Project, file))}
		if len(f.Problem) > 0 {
			result.State = validationInvalid
		}
		result.Feature = append(result.Feature, f)
	}
	return validation{result: result}, nil
}

// Each feature file of sources, and each one's scenario names by file name for the selection's check.
func (u *validateUseCase) features(ctx context.Context, sources []model.FeatureSource, selection model.Selection, project model.Project, pathOf func(string) string) (*ValidateResult, map[string][]string) {
	result := &ValidateResult{State: validationOK, Feature: make([]ValidateFeature, 0, len(sources))}
	names := map[string][]string{}
	for _, fs := range sources {
		file := fs.Name()
		// A group error comes with its feature, whose steps are still checked.
		feature, err := u.parser.Parse(ctx, fs)
		f := ValidateFeature{
			Path:              u.mask.Mask(pathOf(file)),
			Name:              feature.Name,
			NumberOfScenarios: len(feature.Pickles),
			Problem:           u.reportableProblems(slices.Concat(u.parseProblems(err), u.stepProblems(feature), u.presetProblems(project, feature))),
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
func (u *validateUseCase) masked(details []appusecase.FieldError) []appusecase.FieldError {
	for i := range details {
		details[i].Reason = u.mask.Mask(details[i].Reason)
	}
	return details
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

// The index, the values file, the preset files and every other file the project's reading found a problem in, sorted.
func (u *validateUseCase) projectFiles(p model.Project) []string {
	var files []string
	candidates := append([]string{p.IndexFile, p.ValuesFile}, slices.Collect(maps.Keys(p.Problems))...)
	for _, preset := range p.Presets {
		candidates = append(candidates, preset.File)
	}
	for _, file := range candidates {
		if file != "" && !slices.Contains(files, file) {
			files = append(files, file)
		}
	}
	slices.Sort(files)
	return files
}

// The problems project's reading found in file, and for the values file and a preset file each value its parameter's
// schema refuses.
func (u *validateUseCase) projectFileProblems(p model.Project, file string) []ValidateProblem {
	values := file == p.ValuesFile || strings.HasPrefix(file, "values.")
	preset := strings.Contains(file, ".preset.")
	var problems []ValidateProblem
	for _, e := range joinedErrors(p.Problems[file]) {
		problem := ValidateProblem{Type: problemInvalidIndex, Reason: e.Error()}
		switch _, syntax := errors.AsType[*config.SyntaxError](e); {
		case syntax:
			problem.Type = problemSyntax
		case preset:
			problem.Type = problemInvalidPreset
		case values:
			problem.Type = problemInvalidValues
		}
		problems = append(problems, problem)
	}
	if file == p.ValuesFile {
		return append(problems, u.refusedValues(p, p.Values, problemInvalidValues)...)
	}
	for _, ps := range p.Presets {
		if ps.File == file {
			problems = append(problems, u.refusedValues(p, ps.Values, problemInvalidPreset)...)
		}
	}
	return problems
}

// Each of values its declared parameter's type refuses; an undeclared parameter is a string, which takes any.
func (u *validateUseCase) refusedValues(p model.Project, values map[string]string, problemType string) []ValidateProblem {
	var problems []ValidateProblem
	for _, name := range slices.Sorted(maps.Keys(values)) {
		param, ok := p.Parameters[name]
		if !ok {
			continue
		}
		if err := runtime.CheckValue(param.Type, values[name]); err != nil {
			problems = append(problems, ValidateProblem{Type: problemType, Reason: fmt.Sprintf("parameter %q: %v", name, err)})
		}
	}
	return problems
}

// A preset tag with an invalid name, or one that names no preset, on its scenario's line. A preset whose file has a
// problem is reported on that file only.
func (u *validateUseCase) presetProblems(project model.Project, feature model.FeatureFile) []ValidateProblem {
	var problems []ValidateProblem
	for _, p := range feature.Pickles {
		name := service.PresetOf(p)
		if name == "" {
			continue
		}
		tag := service.PresetTagPrefix + name
		problem := ValidateProblem{Type: problemPreset, Line: model.SourcedPickle{Pickle: p}.Line()}
		_, found := project.Presets[name]
		_, yamlProblem := project.Problems[name+".preset.yaml"]
		_, jsonProblem := project.Problems[name+".preset.json"]
		switch {
		case !service.ValidPresetName(name):
			problem.Reason = tag + ": a preset's name holds lowercase letters, digits and underscores only"
		case !found && !yamlProblem && !jsonProblem:
			problem.Reason = fmt.Sprintf("%s names no preset: the project holds no %s.preset.yaml or %s.preset.json", tag, name, name)
		default:
			continue
		}
		problems = append(problems, problem)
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
